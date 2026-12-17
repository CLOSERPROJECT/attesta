import { describe, expect, test, vi } from 'vitest';

import type { TaskFormBundle } from '../form/task-form-bundle.js';
import { normalizeTaskAddress, taskAddressKey } from '../task-address.js';
import type { TaskFormPort } from '../task-form-port.js';
import { createTimelineFormCache } from './timeline-form-cache.svelte.js';

const bundle = (taskId: string): TaskFormBundle => ({
	jobId: 'intake',
	taskId,
	jobInstanceId: 'NIR-1',
	title: taskId,
	surface: 'live',
	schema: { type: 'object' },
	uiSchema: {},
	initialData: {},
	chrome: [],
	chromeFieldIds: [],
	sealFieldIds: [],
	bindings: { domain: {} }
});

function addr(taskId: string) {
	return normalizeTaskAddress({
		stream: 'pv-recovery',
		instance: 'NIR-1',
		jobId: 'intake',
		jobInstanceId: 'NIR-1',
		taskId
	});
}

describe('TimelineFormCache', () => {
	test('preloads with concurrency cap and putReady skips fetch', async () => {
		const fetch = vi.fn(async (req: { taskId: string }) => {
			await new Promise((r) => setTimeout(r, 20));
			return bundle(req.taskId);
		});
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort,
			concurrency: 2
		});
		cache.beginScope('pv-recovery|NIR-1');
		cache.enqueue([addr('a'), addr('b'), addr('c'), addr('d')]);
		expect(fetch).toHaveBeenCalledTimes(2);

		const readyAddr = addr('e');
		cache.putReady(readyAddr, bundle('e'));
		expect(cache.get(taskAddressKey(readyAddr))?.status).toBe('ready');
		expect(fetch).toHaveBeenCalledTimes(2);

		await vi.waitFor(() => {
			expect(cache.get(taskAddressKey(addr('a')))?.status).toBe('ready');
			expect(cache.get(taskAddressKey(addr('d')))?.status).toBe('ready');
		});
		expect(fetch).toHaveBeenCalledTimes(4);
		cache.dispose();
	});

	test('scope change aborts queue and clears entries', async () => {
		let resolveFetch!: (b: TaskFormBundle) => void;
		const fetch = vi.fn(
			() =>
				new Promise<TaskFormBundle>((resolve) => {
					resolveFetch = resolve;
				})
		);
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort,
			concurrency: 4
		});
		cache.beginScope('s1');
		cache.enqueue([addr('a')]);
		expect(cache.get(taskAddressKey(addr('a')))?.status).toBe('loading');
		cache.beginScope('s2');
		expect(cache.get(taskAddressKey(addr('a')))).toBeUndefined();
		resolveFetch(bundle('a'));
		await Promise.resolve();
		expect(cache.get(taskAddressKey(addr('a')))).toBeUndefined();
		cache.dispose();
	});

	test('invalidate drops entry', () => {
		const cache = createTimelineFormCache({
			taskForm: { fetch: async () => bundle('a'), peekNumbering: async () => undefined }
		});
		cache.beginScope('s');
		const a = addr('a');
		cache.putReady(a, bundle('a'));
		cache.invalidate(taskAddressKey(a));
		expect(cache.get(taskAddressKey(a))).toBeUndefined();
		cache.dispose();
	});

	test('beginFreshDraft advances draftGeneration and keeps ready bundle', () => {
		const cache = createTimelineFormCache({
			taskForm: { fetch: async () => bundle('a'), peekNumbering: async () => undefined }
		});
		cache.beginScope('s');
		const a = addr('a');
		const ready = bundle('a');
		cache.putReady(a, ready);
		const before = cache.get(taskAddressKey(a));
		expect(before?.status).toBe('ready');
		expect(before?.draftGeneration).toBe(0);

		cache.beginFreshDraft(a);

		const after = cache.get(taskAddressKey(a));
		expect(after?.status).toBe('ready');
		expect(after?.bundle).toBe(ready);
		expect(after?.draftGeneration).toBe(1);

		cache.beginFreshDraft(a);
		expect(cache.get(taskAddressKey(a))?.draftGeneration).toBe(2);
		cache.dispose();
	});

	test('beginFreshDraft is a no-op when address has no entry', () => {
		const cache = createTimelineFormCache({
			taskForm: { fetch: async () => bundle('a'), peekNumbering: async () => undefined }
		});
		cache.beginScope('s');
		cache.beginFreshDraft(addr('missing'));
		expect(cache.get(taskAddressKey(addr('missing')))).toBeUndefined();
		cache.dispose();
	});

	test('refreshAllAfterDomainCommit keeps ready paint until fresh lands then bumps draftGeneration', async () => {
		const stale = bundle('a');
		stale.bindings = { domain: { lot: { 'LOT-1': {} } } };
		const fresh = bundle('a');
		fresh.bindings = { domain: { lot: { 'LOT-1': {}, 'LOT-2': {} } } };

		let resolveFetch!: (b: TaskFormBundle) => void;
		const fetch = vi.fn(
			() =>
				new Promise<TaskFormBundle>((resolve) => {
					resolveFetch = resolve;
				})
		);
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort
		});
		cache.beginScope('pv-recovery|NIR-1');
		const a = addr('a');
		cache.putReady(a, stale);
		expect(cache.get(taskAddressKey(a))?.draftGeneration).toBe(0);

		const wave = cache.refreshAllAfterDomainCommit();

		// Always-open composer: mid-wave must not drop to skeleton (loading + null bundle).
		const mid = cache.get(taskAddressKey(a));
		expect(mid?.status).toBe('ready');
		expect(mid?.bundle).toBe(stale);
		expect(mid?.draftGeneration).toBe(0);
		expect(fetch).toHaveBeenCalledTimes(1);

		resolveFetch(fresh);
		await wave;
		const ready = cache.get(taskAddressKey(a));
		expect(ready?.status).toBe('ready');
		expect(ready?.bundle).toBe(fresh);
		expect(ready?.draftGeneration).toBe(1);
		cache.dispose();
	});

	test('refreshAllAfterDomainCommit soft-refetches every ready entry in scope', async () => {
		const fetch = vi.fn(async (req: { taskId: string }) => bundle(req.taskId));
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort,
			concurrency: 4
		});
		cache.beginScope('pv-recovery|NIR-1');
		const staleA = bundle('a');
		const staleB = bundle('b');
		const staleC = bundle('c');
		cache.putReady(addr('a'), staleA);
		cache.putReady(addr('b'), staleB);
		cache.putReady(addr('c'), staleC);
		expect(fetch).toHaveBeenCalledTimes(0);

		const wave = cache.refreshAllAfterDomainCommit();

		expect(cache.get(taskAddressKey(addr('a')))?.status).toBe('ready');
		expect(cache.get(taskAddressKey(addr('a')))?.bundle).toBe(staleA);
		expect(cache.get(taskAddressKey(addr('b')))?.status).toBe('ready');
		expect(cache.get(taskAddressKey(addr('b')))?.bundle).toBe(staleB);
		expect(cache.get(taskAddressKey(addr('c')))?.status).toBe('ready');
		expect(cache.get(taskAddressKey(addr('c')))?.bundle).toBe(staleC);

		await wave;
		expect(cache.get(taskAddressKey(addr('a')))?.status).toBe('ready');
		expect(cache.get(taskAddressKey(addr('b')))?.status).toBe('ready');
		expect(cache.get(taskAddressKey(addr('c')))?.status).toBe('ready');
		expect(fetch).toHaveBeenCalledTimes(3);
		expect(cache.get(taskAddressKey(addr('a')))?.draftGeneration).toBe(1);
		expect(cache.get(taskAddressKey(addr('b')))?.draftGeneration).toBe(1);
		expect(cache.get(taskAddressKey(addr('c')))?.draftGeneration).toBe(1);
		cache.dispose();
	});

	test('refreshAllAfterDomainCommit hard-restarts error entries then bumps draftGeneration', async () => {
		const fetch = vi.fn<TaskFormPort['fetch']>(async () => {
			throw new Error('first fail');
		});
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort
		});
		cache.beginScope('pv-recovery|NIR-1');
		const a = addr('a');
		cache.enqueue([a]);
		await vi.waitFor(() => {
			expect(cache.get(taskAddressKey(a))?.status).toBe('error');
		});

		const fresh = bundle('a');
		fetch.mockImplementation(async () => fresh);
		const wave = cache.refreshAllAfterDomainCommit();
		expect(cache.get(taskAddressKey(a))?.status).toBe('loading');
		expect(cache.get(taskAddressKey(a))?.bundle).toBeNull();
		await wave;
		expect(cache.get(taskAddressKey(a))?.status).toBe('ready');
		expect(cache.get(taskAddressKey(a))?.bundle).toBe(fresh);
		expect(cache.get(taskAddressKey(a))?.draftGeneration).toBe(1);
		cache.dispose();
	});

	test('revalidateAll keeps ready status and old bundle while fetching', async () => {
		const stale = bundle('a');
		stale.title = 'old';
		const fresh = bundle('a');
		fresh.title = 'new';
		let resolveFetch!: (b: TaskFormBundle) => void;
		const fetch = vi.fn(
			() =>
				new Promise<TaskFormBundle>((resolve) => {
					resolveFetch = resolve;
				})
		);
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort
		});
		cache.beginScope('s');
		const a = addr('a');
		cache.putReady(a, stale);

		const wave = cache.revalidateAll({ hold: () => false });

		const mid = cache.get(taskAddressKey(a));
		expect(mid?.status).toBe('ready');
		expect(mid?.bundle).toBe(stale);
		expect(mid?.stale).toBeFalsy();

		resolveFetch(fresh);
		await wave;
		expect(cache.get(taskAddressKey(a))?.bundle).toBe(fresh);
		expect(cache.get(taskAddressKey(a))?.status).toBe('ready');
		cache.dispose();
	});

	test('revalidateAll swaps a non-held entry and calls onSwap once', async () => {
		const stale = bundle('a');
		stale.title = 'old';
		const fresh = bundle('a');
		fresh.title = 'new';
		const fetch = vi.fn(async () => fresh);
		const onSwap = vi.fn();
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort
		});
		cache.beginScope('s');
		const a = addr('a');
		cache.putReady(a, stale);

		await cache.revalidateAll({ hold: () => false, onSwap });
		expect(cache.get(taskAddressKey(a))?.bundle).toBe(fresh);
		expect(onSwap).toHaveBeenCalledTimes(1);
		expect(onSwap).toHaveBeenCalledWith(a);
		expect(cache.get(taskAddressKey(a))?.stale).toBe(false);
		cache.dispose();
	});

	test('revalidateAll holds an open entry then acceptStale swaps and bumps draftGeneration', async () => {
		const stale = bundle('a');
		stale.title = 'old';
		const fresh = bundle('a');
		fresh.title = 'new';
		const fetch = vi.fn(async () => fresh);
		const onSwap = vi.fn();
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort
		});
		cache.beginScope('s');
		const a = addr('a');
		cache.putReady(a, stale);

		await cache.revalidateAll({ hold: () => true, onSwap });
		expect(cache.get(taskAddressKey(a))?.stale).toBe(true);
		expect(cache.get(taskAddressKey(a))?.bundle).toBe(stale);
		expect(onSwap).not.toHaveBeenCalled();
		expect(cache.get(taskAddressKey(a))?.draftGeneration).toBe(0);

		cache.acceptStale(taskAddressKey(a));
		expect(cache.get(taskAddressKey(a))?.bundle).toBe(fresh);
		expect(cache.get(taskAddressKey(a))?.stale).toBe(false);
		expect(cache.get(taskAddressKey(a))?.draftGeneration).toBe(1);
		cache.dispose();
	});

	test('held revalidate failure marks stale and acceptStale refetches', async () => {
		let n = 0;
		let resolveOk!: (b: TaskFormBundle) => void;
		const fetch = vi.fn(() => {
			n += 1;
			if (n === 1) return Promise.reject(new Error('network'));
			return new Promise<TaskFormBundle>((resolve) => {
				resolveOk = resolve;
			});
		});
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort
		});
		cache.beginScope('s');
		const a = addr('a');
		const stale = bundle('a');
		cache.putReady(a, stale);

		await cache.revalidateAll({ hold: () => true });
		expect(cache.get(taskAddressKey(a))?.stale).toBe(true);
		expect(cache.get(taskAddressKey(a))?.bundle).toBe(stale);
		expect(cache.get(taskAddressKey(a))?.draftGeneration).toBe(0);

		cache.acceptStale(taskAddressKey(a));
		expect(cache.get(taskAddressKey(a))?.status).toBe('loading');
		expect(fetch).toHaveBeenCalledTimes(2);

		const fresh = bundle('a');
		fresh.title = 'recovered';
		resolveOk(fresh);
		await vi.waitFor(() => {
			expect(cache.get(taskAddressKey(a))?.status).toBe('ready');
		});
		expect(cache.get(taskAddressKey(a))?.bundle).toBe(fresh);
		expect(cache.get(taskAddressKey(a))?.draftGeneration).toBe(1);
		cache.dispose();
	});

	test('revalidateAll evaluates hold when the fetch lands', async () => {
		const stale = bundle('a');
		const fresh = bundle('a');
		fresh.title = 'new';
		let resolveFetch!: (b: TaskFormBundle) => void;
		const fetch = vi.fn(
			() =>
				new Promise<TaskFormBundle>((resolve) => {
					resolveFetch = resolve;
				})
		);
		let holdOpen = false;
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort
		});
		cache.beginScope('s');
		const a = addr('a');
		cache.putReady(a, stale);

		const wave = cache.revalidateAll({ hold: () => holdOpen });
		holdOpen = true;
		resolveFetch(fresh);
		await wave;
		expect(cache.get(taskAddressKey(a))?.stale).toBe(true);
		expect(cache.get(taskAddressKey(a))?.bundle).toBe(stale);
		cache.dispose();
	});

	test('beginScope during revalidation discards the result', async () => {
		const stale = bundle('a');
		stale.title = 'old';
		const fresh = bundle('a');
		fresh.title = 'new';
		let resolveFetch!: (b: TaskFormBundle) => void;
		const fetch = vi.fn(
			() =>
				new Promise<TaskFormBundle>((resolve) => {
					resolveFetch = resolve;
				})
		);
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort
		});
		cache.beginScope('s1');
		const a = addr('a');
		cache.putReady(a, stale);

		const wave = cache.revalidateAll({ hold: () => false });
		cache.beginScope('s2');
		resolveFetch(fresh);
		await wave;
		// putReady carries across beginScope; the in-flight revalidate must not swap.
		expect(cache.get(taskAddressKey(a))?.bundle?.title).toBe('old');
		cache.dispose();
	});

	test('revalidateAll refetches error entries', async () => {
		const fetch = vi.fn<TaskFormPort['fetch']>(async () => {
			throw new Error('first fail');
		});
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort
		});
		cache.beginScope('s');
		const a = addr('a');
		cache.enqueue([a]);
		await vi.waitFor(() => {
			expect(cache.get(taskAddressKey(a))?.status).toBe('error');
		});
		expect(fetch).toHaveBeenCalledTimes(1);

		const fresh = bundle('a');
		fetch.mockImplementation(async () => fresh);
		const wave = cache.revalidateAll({ hold: () => false });
		expect(cache.get(taskAddressKey(a))?.status).toBe('loading');
		await wave;
		expect(cache.get(taskAddressKey(a))?.status).toBe('ready');
		expect(cache.get(taskAddressKey(a))?.bundle).toBe(fresh);
		expect(fetch).toHaveBeenCalledTimes(2);
		cache.dispose();
	});

	test('BootPreview scope stamps preview on TaskFormPort fetch', async () => {
		const fetch = vi.fn<TaskFormPort['fetch']>(async (req) => {
			expect(req.preview).toBe(true);
			expect(req.instance).toBeUndefined();
			return {
				...bundle(req.taskId),
				jobInstanceId: '',
				surface: 'live'
			};
		});
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort
		});
		cache.beginScope('pv-recovery||preview', { preview: true });
		const leaf = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: '',
			jobId: 'lot_processing',
			jobInstanceId: 'new',
			taskId: 'startLot'
		});
		cache.enqueue([leaf]);
		await vi.waitFor(() => {
			expect(cache.get(taskAddressKey(leaf))?.status).toBe('ready');
		});
		expect(fetch).toHaveBeenCalledOnce();
		cache.dispose();
	});
});

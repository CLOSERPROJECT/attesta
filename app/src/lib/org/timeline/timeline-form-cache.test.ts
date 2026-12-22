import { describe, expect, test, vi } from 'vitest';

import type { TaskFormBundle } from '../form/task-form-bundle.js';
import { normalizeTaskAddress, taskAddressKey } from '../task-address.js';
import type { TaskFormPort } from '../task-form-port.js';
import { createTimelineFormCache, formEntryKey } from './timeline-form-cache.svelte.js';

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
	test('putReady skips fetch', () => {
		const fetch = vi.fn(async (req: { taskId: string }) => bundle(req.taskId));
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort
		});
		cache.beginStream('pv-recovery|NIR-1');
		const readyAddr = addr('e');
		cache.putReady(readyAddr, bundle('e'));
		cache.enqueue([readyAddr]);
		expect(cache.get(taskAddressKey(readyAddr))?.status).toBe('ready');
		expect(fetch).not.toHaveBeenCalled();
		cache.dispose();
	});

	test('seeded provisional starts get their own entry and send the seed on fetch', async () => {
		const fetch = vi.fn(async (req: { taskId: string }) => bundle(req.taskId));
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort
		});
		cache.beginStream('pv-recovery|NIR-1');
		const start = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: 'NIR-1',
			jobId: 'lot_processing',
			jobInstanceId: '',
			taskId: 'weigh'
		});
		cache.enqueueSeeded([
			{ address: start, seed: { lotId: 'L1' } },
			{ address: start, seed: { lotId: 'L2' } }
		]);
		await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(2));
		expect(fetch.mock.calls.map(([req]) => (req as { seed?: unknown }).seed)).toEqual([
			{ lotId: 'L1' },
			{ lotId: 'L2' }
		]);
		const l1 = formEntryKey(start, { lotId: 'L1' });
		expect(l1).not.toBe(taskAddressKey(start));
		await vi.waitFor(() => expect(cache.get(l1)?.status).toBe('ready'));
		expect(cache.get(l1)?.seed).toEqual({ lotId: 'L1' });

		cache.beginFreshDraft(start, { lotId: 'L1' });
		expect(cache.get(l1)?.draftGeneration).toBe(1);
		expect(cache.get(formEntryKey(start, { lotId: 'L2' }))?.draftGeneration).toBe(0);
		cache.dispose();
	});

	test('beginFreshDraft advances draftGeneration and keeps ready bundle', () => {
		const cache = createTimelineFormCache({
			taskForm: { fetch: async () => bundle('a'), peekNumbering: async () => undefined }
		});
		cache.beginStream('s');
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
		cache.beginStream('s');
		cache.beginFreshDraft(addr('missing'));
		expect(cache.get(taskAddressKey(addr('missing')))).toBeUndefined();
		cache.dispose();
	});

	test('a spent form keeps ready paint until fresh lands then bumps draftGeneration', async () => {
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
		cache.beginStream('pv-recovery|NIR-1');
		const a = addr('a');
		cache.putReady(a, stale);
		expect(cache.get(taskAddressKey(a))?.draftGeneration).toBe(0);

		const wave = cache.revalidateAll({ hold: () => false, spent: [taskAddressKey(a)] });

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

	test('revalidateAll soft-refetches every ready entry in the stream', async () => {
		const fetch = vi.fn(async (req: { taskId: string }) => bundle(req.taskId));
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort,
			concurrency: 4
		});
		cache.beginStream('pv-recovery|NIR-1');
		const staleA = bundle('a');
		const staleB = bundle('b');
		const staleC = bundle('c');
		cache.putReady(addr('a'), staleA);
		cache.putReady(addr('b'), staleB);
		cache.putReady(addr('c'), staleC);
		expect(fetch).toHaveBeenCalledTimes(0);

		const wave = cache.revalidateAll({
			hold: () => false,
			spent: ['a', 'b', 'c'].map((id) => taskAddressKey(addr(id)))
		});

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

	test('revalidateAll hard-restarts a spent error entry then bumps draftGeneration', async () => {
		const fetch = vi.fn<TaskFormPort['fetch']>(async () => {
			throw new Error('first fail');
		});
		const cache = createTimelineFormCache({
			taskForm: { fetch, peekNumbering: async () => undefined } satisfies TaskFormPort
		});
		cache.beginStream('pv-recovery|NIR-1');
		const a = addr('a');
		cache.enqueue([a]);
		await vi.waitFor(() => {
			expect(cache.get(taskAddressKey(a))?.status).toBe('error');
		});

		const fresh = bundle('a');
		fetch.mockImplementation(async () => fresh);
		const wave = cache.revalidateAll({ hold: () => false, spent: [taskAddressKey(a)] });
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
		cache.beginStream('s');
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
		cache.beginStream('s');
		const a = addr('a');
		cache.putReady(a, stale);

		await cache.revalidateAll({ hold: () => false, onSwap });
		expect(cache.get(taskAddressKey(a))?.bundle).toBe(fresh);
		expect(onSwap).toHaveBeenCalledTimes(1);
		expect(onSwap).toHaveBeenCalledWith({ address: a, seed: {} });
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
		cache.beginStream('s');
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

	test('held revalidate failure: acceptStale keeps the form mounted until data arrives', async () => {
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
		cache.beginStream('s');
		const a = addr('a');
		const mounted = bundle('a');
		cache.putReady(a, mounted);

		await cache.revalidateAll({ hold: () => true });
		expect(cache.get(taskAddressKey(a))?.refreshFailed).toBe(true);
		expect(cache.get(taskAddressKey(a))?.stale ?? false).toBe(false);
		expect(cache.get(taskAddressKey(a))?.bundle).toBe(mounted);
		expect(cache.get(taskAddressKey(a))?.draftGeneration).toBe(0);

		const onSwap = vi.fn();
		const accepted = cache.acceptStale(taskAddressKey(a), { onSwap });
		expect(cache.get(taskAddressKey(a))?.bundle).toBe(mounted);
		expect(onSwap).not.toHaveBeenCalled();
		expect(fetch).toHaveBeenCalledTimes(2);

		const fresh = bundle('a');
		fresh.title = 'recovered';
		resolveOk(fresh);
		await accepted;
		expect(onSwap).toHaveBeenCalledTimes(1);
		expect(cache.get(taskAddressKey(a))?.bundle).toBe(fresh);
		expect(cache.get(taskAddressKey(a))?.refreshFailed).toBe(false);
		expect(cache.get(taskAddressKey(a))?.draftGeneration).toBe(1);
		cache.dispose();
	});

	test('beginFreshDraft after a failed refetch clears the form and keeps saying so', async () => {
		const cache = createTimelineFormCache({
			taskForm: {
				fetch: async () => {
					throw new Error('network');
				},
				peekNumbering: async () => undefined
			}
		});
		cache.beginStream('s');
		const a = addr('a');
		const mounted = bundle('a');
		cache.putReady(a, mounted);
		await cache.revalidateAll({ hold: () => true });

		cache.beginFreshDraft(a);
		expect(cache.get(taskAddressKey(a))?.bundle).toBe(mounted);
		expect(cache.get(taskAddressKey(a))?.draftGeneration).toBe(1);
		expect(cache.get(taskAddressKey(a))?.refreshFailed).toBe(true);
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
		cache.beginStream('s');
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

	test('beginStream during revalidation discards the result', async () => {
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
		cache.beginStream('s1');
		const a = addr('a');
		cache.putReady(a, stale);

		const wave = cache.revalidateAll({ hold: () => false });
		cache.beginStream('s2');
		resolveFetch(fresh);
		await wave;
		// putReady carries across beginStream; the in-flight revalidate must not swap.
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
		cache.beginStream('s');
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

	test('BootPreview stream stamps preview on TaskFormPort fetch', async () => {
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
		cache.beginStream('pv-recovery||preview', { preview: true });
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

	test('revalidateAll keeps a held form current when only unread facts moved', async () => {
		const mounted = { ...bundle('a'), numbering: { pallet: 4 } };
		mounted.bindings = { domain: { truck: { T1: {} } } };
		const fresh = { ...bundle('a'), numbering: { pallet: 5 } };
		fresh.bindings = { domain: { truck: { T1: {}, T2: {} } } };
		const cache = createTimelineFormCache({
			taskForm: { fetch: async () => fresh, peekNumbering: async () => undefined }
		});
		cache.beginStream('s');
		const a = addr('a');
		cache.putReady(a, mounted);

		await cache.revalidateAll({ hold: () => true });
		const entry = cache.get(taskAddressKey(a));
		expect(entry?.stale).toBe(false);
		expect(entry?.draftGeneration).toBe(0);
		expect(entry?.bundle?.numbering).toEqual({ pallet: 5 });
		cache.dispose();
	});

	test('beginFreshDraft on a held form takes the newest bundle', async () => {
		const fresh = { ...bundle('a'), title: 'new' };
		const cache = createTimelineFormCache({
			taskForm: { fetch: async () => fresh, peekNumbering: async () => undefined }
		});
		cache.beginStream('s');
		const a = addr('a');
		cache.putReady(a, bundle('a'));
		await cache.revalidateAll({ hold: () => true });

		cache.beginFreshDraft(a);
		const entry = cache.get(taskAddressKey(a));
		expect(entry?.bundle).toBe(fresh);
		expect(entry?.stale).toBe(false);
		expect(entry?.draftGeneration).toBe(1);
		cache.dispose();
	});
});

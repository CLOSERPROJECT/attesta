import { describe, expect, test, vi } from 'vitest';

import { normalizeTaskAddress, taskAddressKey, type TaskAddress } from '../task-address.js';
import { PreloadCache, type PreloadStatus, type Refetched } from './preload-cache.svelte.js';

type FakeEntry = {
	key: string;
	address: TaskAddress;
	status: PreloadStatus;
	value: string | null;
	error: string | null;
};

type Deferred = { resolve: (v: string) => void; reject: (e: Error) => void };

function addr(taskId: string): TaskAddress {
	return normalizeTaskAddress({
		stream: 'pv-recovery',
		instance: 'NIR-1',
		jobId: 'intake',
		jobInstanceId: 'NIR-1',
		taskId
	});
}

const key = (taskId: string) => taskAddressKey(addr(taskId));

/** Every fetch parks until the test resolves it, so ordering is explicit. */
function setup(concurrency = 2) {
	const pending = new Map<string, Deferred[]>();
	const fetch = vi.fn(
		(a: TaskAddress) =>
			new Promise<string>((resolve, reject) => {
				const list = pending.get(a.taskId) ?? [];
				list.push({ resolve, reject });
				pending.set(a.taskId, list);
			})
	);
	const entry = (
		a: TaskAddress,
		k: string,
		status: PreloadStatus,
		value: string | null = null,
		error: string | null = null
	): FakeEntry => ({ key: k, address: a, status, value, error });
	const cache = new PreloadCache<FakeEntry, string>(
		{
			key: taskAddressKey,
			fetch,
			idle: (a, k) => entry(a, k, 'idle'),
			loading: (a, k) => entry(a, k, 'loading'),
			ready: (a, k, value) => entry(a, k, 'ready', value),
			failed: (a, k, err) => entry(a, k, 'error', null, (err as Error).message)
		},
		concurrency
	);
	cache.beginStream('s');
	const next = (taskId: string): Deferred => {
		const d = pending.get(taskId)?.shift();
		if (!d) throw new Error(`no fetch in flight for ${taskId}`);
		return d;
	};
	const flush = () => new Promise((r) => setTimeout(r, 0));
	return { cache, fetch, next, flush, entry };
}

describe('PreloadCache', () => {
	test('queue caps in-flight fetches at concurrency and drains as they land', async () => {
		const { cache, fetch, next, flush } = setup(2);
		cache.enqueue(['a', 'b', 'c', 'd'].map(addr));
		expect(fetch).toHaveBeenCalledTimes(2);
		expect(cache.get(key('a'))?.status).toBe('loading');
		expect(cache.get(key('c'))?.status).toBe('idle');

		next('a').resolve('A');
		await flush();
		expect(cache.get(key('a'))).toMatchObject({ status: 'ready', value: 'A' });
		expect(fetch).toHaveBeenCalledTimes(3);

		next('b').resolve('B');
		next('c').resolve('C');
		await flush();
		next('d').resolve('D');
		await flush();
		expect(fetch).toHaveBeenCalledTimes(4);
		expect(cache.get(key('d'))?.status).toBe('ready');
		cache.dispose();
	});

	test('a failed fetch becomes an error entry through the policy', async () => {
		const { cache, next, flush } = setup();
		cache.enqueue([addr('a')]);
		next('a').reject(new Error('boom'));
		await flush();
		expect(cache.get(key('a'))).toMatchObject({ status: 'error', error: 'boom' });
		cache.dispose();
	});

	test('enqueue skips queued, loading, ready and error keys', async () => {
		const { cache, fetch, next, flush, entry } = setup(1);
		cache.set(entry(addr('ready'), key('ready'), 'ready', 'R'));
		cache.set(entry(addr('error'), key('error'), 'error', null, 'x'));
		cache.enqueue([addr('ready'), addr('error'), addr('a'), addr('b')]);
		cache.enqueue([addr('a'), addr('b')]);
		expect(fetch).toHaveBeenCalledTimes(1);
		expect(fetch.mock.calls[0]?.[0].taskId).toBe('a');

		next('a').resolve('A');
		await flush();
		expect(fetch).toHaveBeenCalledTimes(2);
		expect(cache.get(key('error'))?.status).toBe('error');
		cache.dispose();
	});

	test('restart shows loading and every waiter joins the one queued fetch', async () => {
		const { cache, fetch, next, flush, entry } = setup(1);
		cache.set(entry(addr('a'), key('a'), 'error', null, 'x'));
		cache.enqueue([addr('busy')]);
		const first = cache.restart(addr('a'));
		const second = cache.restart(addr('a'));
		expect(cache.get(key('a'))?.status).toBe('loading');
		expect(fetch).toHaveBeenCalledTimes(1);

		let joined = 0;
		void first.then(() => (joined += 1));
		void second.then(() => (joined += 1));
		next('busy').resolve('B');
		await flush();
		expect(fetch).toHaveBeenCalledTimes(2);
		expect(joined).toBe(0);

		next('a').resolve('A');
		await Promise.all([first, second]);
		expect(joined).toBe(2);
		expect(cache.get(key('a'))).toMatchObject({ status: 'ready', value: 'A' });
		cache.dispose();
	});

	test('restarts of many keys respect concurrency', async () => {
		const { cache, fetch, next, flush, entry } = setup(2);
		const ids = ['a', 'b', 'c', 'd', 'e', 'f'];
		for (const id of ids) cache.set(entry(addr(id), key(id), 'error', null, 'x'));
		const wave = Promise.all(ids.map((id) => cache.restart(addr(id))));
		expect(fetch).toHaveBeenCalledTimes(2);
		for (const id of ids) expect(cache.get(key(id))?.status).toBe('loading');

		for (const id of ids) {
			next(id).resolve(id);
			await flush();
		}
		await wave;
		expect(fetch).toHaveBeenCalledTimes(6);
		for (const id of ids) expect(cache.get(key(id))?.status).toBe('ready');
		cache.dispose();
	});

	test('stream change aborts the queue, discards in-flight results and clears entries', async () => {
		const { cache, fetch, next, flush } = setup(1);
		cache.enqueue([addr('a'), addr('b')]);
		expect(cache.beginStream('s')).toBe(false);
		expect(cache.beginStream('s2')).toBe(true);
		expect(cache.get(key('a'))).toBeUndefined();

		next('a').resolve('A');
		await flush();
		expect(cache.get(key('a'))).toBeUndefined();
		expect(fetch).toHaveBeenCalledTimes(1);
		cache.dispose();
	});

	test('stream change settles waiters of discarded fetches', async () => {
		const { cache, entry } = setup(1);
		cache.set(entry(addr('a'), key('a'), 'error', null, 'x'));
		cache.enqueue([addr('busy')]);
		const done = cache.restart(addr('a'));
		cache.beginStream('s2');
		await done;
		expect(cache.get(key('a'))).toBeUndefined();
		cache.dispose();
	});

	test('carried entries survive exactly one stream change', () => {
		const { cache, entry } = setup();
		const a = entry(addr('a'), key('a'), 'ready', 'A');
		const b = entry(addr('b'), key('b'), 'ready', 'B');
		cache.set(a);
		cache.set(b);
		cache.carry(a);
		cache.carry(b);
		cache.uncarry(key('b'));
		const a2 = { ...a, value: 'A2' };
		cache.recarry(a2);
		cache.recarry(entry(addr('c'), key('c'), 'ready', 'C'));

		cache.beginStream('s2');
		expect(cache.entries).toEqual({ [key('a')]: a2 });
		cache.beginStream('s3');
		expect(cache.entries).toEqual({});
		cache.dispose();
	});

	test('refetch lands ok or error, outside the concurrency cap', async () => {
		const { cache, fetch } = setup(1);
		cache.enqueue([addr('busy')]);
		const landed: Refetched<string>[] = [];
		await cache.refetch(
			key('a'),
			async () => 'A',
			(r) => landed.push(r)
		);
		await cache.refetch(
			key('a'),
			async () => {
				throw new Error('boom');
			},
			(r) => landed.push(r)
		);
		expect(landed).toEqual([
			{ ok: true, value: 'A' },
			{ ok: false, error: new Error('boom') }
		]);
		expect(fetch).toHaveBeenCalledTimes(1);
		cache.dispose();
	});

	test('refetch superseded by a newer one for the key does not land', async () => {
		const { cache } = setup();
		let resolveOld!: (v: string) => void;
		const land = vi.fn();
		const old = cache.refetch(key('a'), () => new Promise<string>((r) => (resolveOld = r)), land);
		const fresh = cache.refetch(key('a'), async () => 'new', land);
		resolveOld('old');
		await Promise.all([old, fresh]);
		expect(land).toHaveBeenCalledTimes(1);
		expect(land).toHaveBeenCalledWith({ ok: true, value: 'new' });
		cache.dispose();
	});

	test('refetch does not land after a stream change or abort', async () => {
		const { cache } = setup();
		const land = vi.fn();
		let resolveA!: (v: string) => void;
		let rejectB!: (e: Error) => void;
		const a = cache.refetch(key('a'), () => new Promise<string>((r) => (resolveA = r)), land);
		const b = cache.refetch(
			key('b'),
			() => new Promise<string>((_, reject) => (rejectB = reject)),
			land
		);
		cache.abort(key('b'));
		cache.beginStream('s2');
		resolveA('A');
		rejectB(new Error('boom'));
		await Promise.all([a, b]);
		expect(land).not.toHaveBeenCalled();
		cache.dispose();
	});

	test('drop dequeues the key and releases its waiters but keeps the entry', async () => {
		const { cache, fetch, next, flush, entry } = setup(1);
		cache.set(entry(addr('a'), key('a'), 'error', null, 'x'));
		cache.enqueue([addr('busy')]);
		const done = cache.restart(addr('a'));
		cache.drop(key('a'));
		await done;
		next('busy').resolve('B');
		await flush();
		expect(fetch).toHaveBeenCalledTimes(1);
		expect(cache.get(key('a'))?.status).toBe('loading');
		cache.dispose();
	});

	test('invalidate drops the entry so the next enqueue fetches again', async () => {
		const { cache, fetch, next, flush } = setup();
		cache.enqueue([addr('a')]);
		next('a').reject(new Error('boom'));
		await flush();
		cache.enqueue([addr('a')]);
		expect(fetch).toHaveBeenCalledTimes(1);

		cache.invalidate(key('a'));
		expect(cache.get(key('a'))).toBeUndefined();
		cache.enqueue([addr('a')]);
		expect(fetch).toHaveBeenCalledTimes(2);
		cache.dispose();
	});

	test('dispose clears entries and discards in-flight results', async () => {
		const { cache, next, flush } = setup();
		cache.enqueue([addr('a')]);
		cache.dispose();
		expect(cache.entries).toEqual({});
		next('a').resolve('A');
		await flush();
		expect(cache.entries).toEqual({});
	});
});

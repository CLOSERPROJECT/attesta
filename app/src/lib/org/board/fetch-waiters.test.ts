import { describe, expect, it } from 'vitest';
import { FetchWaiters, joinFetches } from './fetch-waiters.js';

describe('FetchWaiters', () => {
	it('wait resolves when settle is called for that key', async () => {
		const waiters = new FetchWaiters();
		const done = waiters.wait('a');
		let settled = false;
		void done.then(() => {
			settled = true;
		});
		await Promise.resolve();
		expect(settled).toBe(false);
		waiters.settle('a');
		await done;
		expect(settled).toBe(true);
	});

	it('take removes waiters so settle is a no-op', async () => {
		const waiters = new FetchWaiters();
		const done = waiters.wait('a');
		const taken = waiters.take('a');
		expect(taken).toHaveLength(1);
		waiters.settle('a');
		expect(taken[0]).toBeTypeOf('function');
		taken[0]!();
		await done;
	});

	it('settleAll resolves every pending key', async () => {
		const waiters = new FetchWaiters();
		const a = waiters.wait('a');
		const b = waiters.wait('b');
		waiters.settleAll();
		await expect(Promise.all([a, b])).resolves.toEqual([undefined, undefined]);
	});

	it('multiple waiters on the same key all settle together', async () => {
		const waiters = new FetchWaiters();
		const first = waiters.wait('a');
		const second = waiters.wait('a');
		waiters.settle('a');
		await expect(Promise.all([first, second])).resolves.toEqual([undefined, undefined]);
	});
});

describe('joinFetches', () => {
	it('resolves to undefined after every pending promise settles', async () => {
		const result = await joinFetches([Promise.resolve(), Promise.resolve()]);
		expect(result).toBeUndefined();
	});
});

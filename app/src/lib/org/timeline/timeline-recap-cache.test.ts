import { describe, expect, test, vi } from 'vitest';

import { normalizeTaskAddress, taskAddressKey } from '../task-address.js';
import {
	EMPTY_TASK_RECAP_TABLE,
	TaskRecapError,
	type TaskRecapPort,
	type TaskRecapRequest,
	type TaskRecapTable
} from '../task-recap-port.js';
import {
	timelineRecapCache,
	createTimelineRecapCache,
	resolveTimelineRecapCache
} from './timeline-recap-cache.svelte.js';

const recap = (taskId: string, n = 1): TaskRecapTable => ({
	mode: 'submission',
	columns: [{ key: 'a', title: 'A' }],
	rows: [
		{
			key: `${taskId}-${n}`,
			cells: { a: n },
			submissionId: '2024-01-01T00:00:00Z',
			timestamp: '2024-01-01T00:00:00Z',
			userId: 'u1',
			userName: 'U1'
		}
	],
	total: 1,
	offset: 0,
	limit: 7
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

describe('TimelineRecapCache', () => {
	test('putReady skips fetch', () => {
		const fetch = vi.fn(async (req: { taskId: string }) => recap(req.taskId));
		const cache = createTimelineRecapCache({ taskRecap: { fetch } satisfies TaskRecapPort });
		cache.beginStream('pv-recovery|NIR-1');
		const readyAddr = addr('e');
		cache.putReady(readyAddr, recap('e'));
		cache.enqueue([readyAddr]);
		expect(cache.get(taskAddressKey(readyAddr))?.status).toBe('ready');
		expect(fetch).not.toHaveBeenCalled();
		cache.dispose();
	});

	test('putLoading and putError seed without fetch', () => {
		const fetch = vi.fn(async () => recap('a'));
		const cache = createTimelineRecapCache({
			taskRecap: { fetch } satisfies TaskRecapPort
		});
		cache.beginStream('s');
		const loading = addr('loading');
		const errored = addr('error');
		cache.putLoading(loading);
		cache.putError(errored, 'seeded boom');
		expect(cache.get(taskAddressKey(loading))?.status).toBe('loading');
		expect(cache.get(taskAddressKey(errored))?.status).toBe('error');
		expect(cache.get(taskAddressKey(errored))?.error).toBe('seeded boom');
		expect(fetch).not.toHaveBeenCalled();
		cache.dispose();
	});

	test('resolveTimelineRecapCache falls back to singleton when context unset', () => {
		const injected = createTimelineRecapCache({
			taskRecap: { fetch: async () => recap('a') }
		});
		expect(resolveTimelineRecapCache(injected)).toBe(injected);
		expect(resolveTimelineRecapCache(undefined)).toBe(timelineRecapCache);
		injected.dispose();
	});

	test('HTTP 404 maps to ready with empty table', async () => {
		const fetch = vi.fn(async () => {
			throw new TaskRecapError('missing', 404);
		});
		const cache = createTimelineRecapCache({
			taskRecap: { fetch } satisfies TaskRecapPort
		});
		cache.beginStream('s');
		cache.enqueue([addr('a')]);
		await vi.waitFor(() => {
			expect(cache.get(taskAddressKey(addr('a')))?.status).toBe('ready');
		});
		expect(cache.get(taskAddressKey(addr('a')))?.table).toEqual(EMPTY_TASK_RECAP_TABLE);
		cache.dispose();
	});

	test('empty table maps to ready with empty rows', async () => {
		const fetch = vi.fn(async () => EMPTY_TASK_RECAP_TABLE);
		const cache = createTimelineRecapCache({
			taskRecap: { fetch } satisfies TaskRecapPort
		});
		cache.beginStream('s');
		cache.enqueue([addr('a')]);
		await vi.waitFor(() => {
			expect(cache.get(taskAddressKey(addr('a')))?.status).toBe('ready');
		});
		expect(cache.get(taskAddressKey(addr('a')))?.table.rows).toEqual([]);
		cache.dispose();
	});

	test('enqueue does not retry error without invalidate', async () => {
		const fetch = vi.fn(async () => {
			throw new TaskRecapError('bad request', 400);
		});
		const cache = createTimelineRecapCache({
			taskRecap: { fetch } satisfies TaskRecapPort
		});
		cache.beginStream('s');
		const a = addr('a');
		cache.enqueue([a]);
		await vi.waitFor(() => {
			expect(cache.get(taskAddressKey(a))?.status).toBe('error');
		});
		expect(fetch).toHaveBeenCalledTimes(1);

		cache.enqueue([a]);
		await Promise.resolve();
		expect(fetch).toHaveBeenCalledTimes(1);
		expect(cache.get(taskAddressKey(a))?.status).toBe('error');

		cache.invalidate(taskAddressKey(a));
		cache.enqueue([a]);
		await vi.waitFor(() => {
			expect(cache.get(taskAddressKey(a))?.status).toBe('error');
		});
		expect(fetch).toHaveBeenCalledTimes(2);
		cache.dispose();
	});

	test('revalidateAll keeps old table until the new table lands', async () => {
		let resolveFetch!: (table: TaskRecapTable) => void;
		const fetch = vi.fn(
			() =>
				new Promise<TaskRecapTable>((resolve) => {
					resolveFetch = resolve;
				})
		);
		const cache = createTimelineRecapCache({
			taskRecap: { fetch } satisfies TaskRecapPort
		});
		cache.beginStream('s');
		const a = addr('a');
		const oldTable = recap('a', 1);
		cache.putReady(a, oldTable);

		const wave = cache.revalidateAll();
		expect(cache.get(taskAddressKey(a))?.status).toBe('ready');
		expect(cache.get(taskAddressKey(a))?.table).toBe(oldTable);

		const nextTable = recap('a', 2);
		resolveFetch(nextTable);
		await wave;
		expect(cache.get(taskAddressKey(a))?.table).toEqual(nextTable);
		expect(cache.get(taskAddressKey(a))?.status).toBe('ready');
		cache.dispose();
	});

	test('revalidateAll keeps old table when refetch fails', async () => {
		const fetch = vi.fn(async () => {
			throw new TaskRecapError('boom', 500);
		});
		const cache = createTimelineRecapCache({
			taskRecap: { fetch } satisfies TaskRecapPort
		});
		cache.beginStream('s');
		const a = addr('a');
		const oldTable = recap('a', 1);
		cache.putReady(a, oldTable);

		await cache.revalidateAll();
		expect(fetch).toHaveBeenCalled();
		expect(cache.get(taskAddressKey(a))?.status).toBe('ready');
		expect(cache.get(taskAddressKey(a))?.table).toBe(oldTable);
		cache.dispose();
	});

	test('revalidateAll re-enqueues error entries', async () => {
		const fetch = vi.fn(async (): Promise<TaskRecapTable> => {
			throw new TaskRecapError('bad request', 400);
		});
		const cache = createTimelineRecapCache({
			taskRecap: { fetch } satisfies TaskRecapPort
		});
		cache.beginStream('s');
		const a = addr('a');
		cache.enqueue([a]);
		await vi.waitFor(() => {
			expect(cache.get(taskAddressKey(a))?.status).toBe('error');
		});
		expect(fetch).toHaveBeenCalledTimes(1);

		fetch.mockImplementation(async () => recap('a', 2));
		await cache.revalidateAll();
		expect(cache.get(taskAddressKey(a))?.status).toBe('ready');
		expect(cache.get(taskAddressKey(a))?.table.rows[0]?.cells.a).toBe(2);
		expect(fetch).toHaveBeenCalledTimes(2);
		cache.dispose();
	});

	test('preload requests the first page', async () => {
		const fetch = vi.fn(async (_req: TaskRecapRequest) => recap('a'));
		const cache = createTimelineRecapCache({ taskRecap: { fetch } satisfies TaskRecapPort });
		cache.beginStream('s');
		cache.enqueue([addr('a')]);
		await vi.waitFor(() => expect(cache.get(taskAddressKey(addr('a')))?.status).toBe('ready'));
		expect(fetch.mock.calls[0]?.[0]).toMatchObject({ offset: 0 });
		expect(fetch.mock.calls[0]?.[0]).not.toHaveProperty('limit');
		expect(fetch.mock.calls[0]?.[0]).not.toHaveProperty('page');
		cache.dispose();
	});

	test('showPage keeps the current page painted until the next page lands', async () => {
		let resolveFetch!: (table: TaskRecapTable) => void;
		const fetch = vi.fn(
			(_req: TaskRecapRequest) =>
				new Promise<TaskRecapTable>((resolve) => {
					resolveFetch = resolve;
				})
		);
		const cache = createTimelineRecapCache({ taskRecap: { fetch } satisfies TaskRecapPort });
		cache.beginStream('s');
		const a = addr('a');
		const key = taskAddressKey(a);
		const page1 = { ...recap('a', 1), total: 25 };
		cache.putReady(a, page1);

		const landed = cache.showPage(a, 7);
		expect(fetch.mock.calls[0]?.[0]).toMatchObject({
			offset: 7
		});
		expect(cache.get(key)?.table).toBe(page1);
		expect(cache.get(key)?.pending).toEqual({ offset: 7, scope: undefined });

		resolveFetch({ ...recap('a', 2), total: 25, offset: 7 });
		await landed;
		expect(cache.get(key)?.table.offset).toBe(7);
		expect(cache.get(key)?.table.rows[0]?.cells.a).toBe(2);
		expect(cache.get(key)?.pending).toBeNull();
		cache.dispose();
	});

	test('revalidateAll refetches the page being shown', async () => {
		const fetch = vi.fn(async (req: TaskRecapRequest) => ({
			...recap('a', 3),
			total: 25,
			offset: req.offset ?? 0
		}));
		const cache = createTimelineRecapCache({ taskRecap: { fetch } satisfies TaskRecapPort });
		cache.beginStream('s');
		const a = addr('a');
		cache.putReady(a, { ...recap('a', 1), total: 25, offset: 14 });

		await cache.revalidateAll();
		expect(fetch.mock.calls[0]?.[0]).toMatchObject({
			offset: 14
		});
		expect(cache.get(taskAddressKey(a))?.table.offset).toBe(14);
		cache.dispose();
	});

	test('revalidateAll during a pending showPage fetches the requested page', async () => {
		const resolvers: Array<(table: TaskRecapTable) => void> = [];
		const fetch = vi.fn(
			(_req: TaskRecapRequest) =>
				new Promise<TaskRecapTable>((resolve) => {
					resolvers.push(resolve);
				})
		);
		const cache = createTimelineRecapCache({ taskRecap: { fetch } satisfies TaskRecapPort });
		cache.beginStream('s');
		const a = addr('a');
		const key = taskAddressKey(a);
		cache.putReady(a, { ...recap('a', 1), total: 25 });

		void cache.showPage(a, 7);
		const wave = cache.revalidateAll();
		expect(fetch.mock.calls[1]?.[0]).toMatchObject({ offset: 7 });

		resolvers[0]?.({ ...recap('a', 9), total: 25, offset: 7 });
		resolvers[1]?.({ ...recap('a', 2), total: 26, offset: 7 });
		await wave;
		expect(cache.get(key)?.table.rows[0]?.cells.a).toBe(2);
		expect(cache.get(key)?.table.total).toBe(26);
		expect(cache.get(key)?.pending).toBeNull();
		cache.dispose();
	});

	test('showPage is a no-op when the offset is landed', () => {
		const fetch = vi.fn(async () => recap('a'));
		const cache = createTimelineRecapCache({ taskRecap: { fetch } satisfies TaskRecapPort });
		cache.beginStream('s');
		const a = addr('a');
		cache.putReady(a, { ...recap('a', 1), total: 25 });
		void cache.showPage(a, 0);
		expect(fetch).not.toHaveBeenCalled();
		cache.dispose();
	});

	test('showPage(0) jumps from a later page even when its rows are stale', async () => {
		const fetch = vi.fn(async (req: TaskRecapRequest) => ({
			...recap('a', 1),
			total: 26,
			offset: req.offset ?? 0
		}));
		const cache = createTimelineRecapCache({ taskRecap: { fetch } satisfies TaskRecapPort });
		cache.beginStream('s');
		const a = addr('a');
		cache.putReady(a, { ...recap('a', 1), total: 25, offset: 7 });
		await cache.showPage(a, 0);
		expect(fetch.mock.calls[0]?.[0]).toMatchObject({ offset: 0 });
		expect(cache.get(taskAddressKey(a))?.table.offset).toBe(0);
		cache.dispose();
	});

	test('showPage(0) overrides a pending later page shown over page 0', async () => {
		const resolvers: Array<(table: TaskRecapTable) => void> = [];
		const fetch = vi.fn(
			(_req: TaskRecapRequest) =>
				new Promise<TaskRecapTable>((resolve) => {
					resolvers.push(resolve);
				})
		);
		const cache = createTimelineRecapCache({ taskRecap: { fetch } satisfies TaskRecapPort });
		cache.beginStream('s');
		const a = addr('a');
		const key = taskAddressKey(a);
		cache.putReady(a, { ...recap('a', 1), total: 25 });

		void cache.showPage(a, 7);
		const landed = cache.showPage(a, 0);
		expect(fetch.mock.calls[1]?.[0]).toMatchObject({ offset: 0 });

		resolvers[0]?.({ ...recap('a', 9), total: 25, offset: 7 });
		resolvers[1]?.({ ...recap('a', 2), total: 26, offset: 0 });
		await landed;
		expect(cache.get(key)?.table.offset).toBe(0);
		expect(cache.get(key)?.pending).toBeNull();
		cache.dispose();
	});

	test('busy covers a page fetch; showPage to the pending offset makes no request', async () => {
		let resolveFetch!: (table: TaskRecapTable) => void;
		const fetch = vi.fn(
			(_req: TaskRecapRequest) =>
				new Promise<TaskRecapTable>((resolve) => {
					resolveFetch = resolve;
				})
		);
		const cache = createTimelineRecapCache({ taskRecap: { fetch } satisfies TaskRecapPort });
		cache.beginStream('s');
		const a = addr('a');
		cache.putReady(a, { ...recap('a', 1), total: 25 });
		expect(cache.busy(a)).toBe(false);

		const landed = cache.showPage(a, 7);
		void cache.showPage(a, 7);
		expect(fetch).toHaveBeenCalledTimes(1);
		expect(cache.busy(a)).toBe(true);

		resolveFetch({ ...recap('a', 2), total: 25, offset: 7 });
		await landed;
		expect(cache.busy(a)).toBe(false);
		cache.dispose();
	});

	test('showPage ignores entries that are not ready', () => {
		const fetch = vi.fn(async () => recap('a'));
		const cache = createTimelineRecapCache({ taskRecap: { fetch } satisfies TaskRecapPort });
		cache.beginStream('s');
		const a = addr('a');
		cache.putLoading(a);
		void cache.showPage(a, 7);
		expect(fetch).not.toHaveBeenCalled();
		expect(cache.get(taskAddressKey(a))?.pending).toBeNull();
		cache.dispose();
	});

	test('showPage keeps the active scope on the request', async () => {
		const fetch = vi.fn(async (req: TaskRecapRequest) => ({
			...recap('a', 2),
			scope: {
				field: 'material',
				active: req.scope ?? '',
				options: [{ key: 'glass', label: 'Glass', count: 25 }]
			},
			total: 25,
			offset: req.offset ?? 0
		}));
		const cache = createTimelineRecapCache({ taskRecap: { fetch } satisfies TaskRecapPort });
		cache.beginStream('s');
		const a = addr('a');
		cache.putReady(a, {
			...recap('a', 1),
			scope: {
				field: 'material',
				active: 'glass',
				options: [{ key: 'glass', label: 'Glass', count: 25 }]
			},
			total: 25
		});
		await cache.showPage(a, 7);
		expect(fetch.mock.calls[0]?.[0]).toMatchObject({
			scope: 'glass',
			offset: 7
		});
		cache.dispose();
	});
});

describe('TimelineRecapCache Scope', () => {
	const options = [
		{ key: 'glass', label: 'Glass', count: 3 },
		{ key: 'plastic', label: 'Plastic', count: 2 }
	];

	function scoped(taskId: string, active: string, n = 1): TaskRecapTable {
		return {
			...recap(taskId, n),
			mode: 'entity',
			rows: [{ ...recap(taskId, n).rows[0]!, key: `${taskId}-${active}-${n}` }],
			scope: { field: 'material', active, options }
		};
	}

	/** Server twin: echoes the asked Scope, clamping unknown keys to the first tab. */
	function scopedPort() {
		return vi.fn(async (req: TaskRecapRequest) => {
			const active = options.some((o) => o.key === req.scope) ? req.scope! : 'glass';
			return scoped(req.taskId, active);
		});
	}

	function setup(fetch: TaskRecapPort['fetch']) {
		const url = { scope: null as string | null };
		const cache = createTimelineRecapCache({
			taskRecap: { fetch },
			scopeReader: () => url.scope
		});
		cache.beginStream('s');
		return { cache, url };
	}

	test('first fetch carries the reader Scope; no default-tab fetch', async () => {
		const fetch = scopedPort();
		const { cache, url } = setup(fetch);
		url.scope = 'plastic';
		const a = addr('a');
		cache.enqueue([a]);
		await vi.waitFor(() => expect(cache.get(taskAddressKey(a))?.status).toBe('ready'));
		expect(fetch).toHaveBeenCalledTimes(1);
		expect(fetch.mock.calls[0]?.[0]).toMatchObject({ scope: 'plastic', offset: 0 });
		expect(cache.get(taskAddressKey(a))?.table.scope?.active).toBe('plastic');
		cache.dispose();
	});

	test('switch fetches the new Scope once with old rows painted, then replaces them', async () => {
		let resolveFetch!: (table: TaskRecapTable) => void;
		const fetch = vi.fn(
			(_req: TaskRecapRequest) =>
				new Promise<TaskRecapTable>((resolve) => {
					resolveFetch = resolve;
				})
		);
		const { cache, url } = setup(fetch);
		const a = addr('a');
		const key = taskAddressKey(a);
		const glass = scoped('a', 'glass');
		cache.putReady(a, glass);

		url.scope = 'plastic';
		const landed = cache.showActiveScope();
		void cache.showActiveScope();
		expect(fetch).toHaveBeenCalledTimes(1);
		expect(fetch.mock.calls[0]?.[0]).toMatchObject({ scope: 'plastic', offset: 0 });
		expect(cache.get(key)?.table).toBe(glass);
		expect(cache.busy(a)).toBe(true);

		const plastic = scoped('a', 'plastic');
		resolveFetch(plastic);
		await landed;
		expect(cache.get(key)?.table).toBe(plastic);
		expect(cache.get(key)?.pending).toBeNull();
		expect(cache.busy(a)).toBe(false);
		cache.dispose();
	});

	test('showActiveScope when the URL tab is already shown makes no request', async () => {
		const fetch = scopedPort();
		const { cache } = setup(fetch);
		cache.putReady(addr('a'), scoped('a', 'glass'));
		await cache.showActiveScope();
		expect(fetch).not.toHaveBeenCalled();
		expect(cache.busy(addr('a'))).toBe(false);
		cache.dispose();
	});

	test('a URL scope change costs exactly one request; re-syncing an unchanged URL costs none', async () => {
		const fetch = scopedPort();
		const { cache, url } = setup(fetch);
		cache.putReady(addr('a'), scoped('a', 'glass'));
		url.scope = 'plastic';
		await cache.showActiveScope();
		expect(fetch).toHaveBeenCalledTimes(1);
		await cache.showActiveScope();
		expect(fetch).toHaveBeenCalledTimes(1);
		cache.dispose();
	});

	test('switch back to a parked tab swaps it in without a request', async () => {
		const fetch = scopedPort();
		const { cache, url } = setup(fetch);
		const a = addr('a');
		const key = taskAddressKey(a);
		const glass = scoped('a', 'glass');
		cache.putReady(a, glass);
		url.scope = 'plastic';
		await cache.showActiveScope();
		expect(fetch).toHaveBeenCalledTimes(1);
		const plastic = cache.get(key)?.table;

		url.scope = 'glass';
		await cache.showActiveScope();
		expect(fetch).toHaveBeenCalledTimes(1);
		expect(cache.get(key)?.table).toBe(glass);

		url.scope = 'plastic';
		await cache.showActiveScope();
		expect(fetch).toHaveBeenCalledTimes(1);
		expect(cache.get(key)?.table).toBe(plastic);
		cache.dispose();
	});

	test('switch back before the new Scope lands keeps the shown table', async () => {
		const fetch = vi.fn((_req: TaskRecapRequest) => new Promise<TaskRecapTable>(() => {}));
		const { cache, url } = setup(fetch);
		const a = addr('a');
		const glass = scoped('a', 'glass');
		cache.putReady(a, glass);
		url.scope = 'plastic';
		void cache.showActiveScope();
		url.scope = 'glass';
		void cache.showActiveScope();
		expect(fetch).toHaveBeenCalledTimes(1);
		expect(cache.busy(a)).toBe(false);
		expect(cache.get(taskAddressKey(a))?.table).toBe(glass);
		expect(cache.get(taskAddressKey(a))?.pending).toBeNull();
		cache.dispose();
	});

	test('revalidateAll keeps the active Scope and drops parked tables', async () => {
		const fetch = scopedPort();
		const { cache, url } = setup(fetch);
		const a = addr('a');
		const b = addr('b');
		cache.putReady(a, scoped('a', 'glass'));
		cache.putReady(b, scoped('b', 'glass'));
		url.scope = 'plastic';
		await cache.showActiveScope();
		expect(fetch).toHaveBeenCalledTimes(2);

		fetch.mockClear();
		await cache.revalidateAll();
		expect(fetch).toHaveBeenCalledTimes(2);
		expect(fetch.mock.calls.map(([req]) => [req.taskId, req.scope])).toEqual([
			['a', 'plastic'],
			['b', 'plastic']
		]);

		fetch.mockClear();
		url.scope = 'glass';
		await cache.showActiveScope();
		expect(fetch).toHaveBeenCalledTimes(2);
		expect(fetch.mock.calls.every(([req]) => req.scope === 'glass')).toBe(true);
		cache.dispose();
	});

	test('Tasks without Scope or lacking the key do not refetch', async () => {
		const fetch = scopedPort();
		const { cache, url } = setup(fetch);
		cache.putReady(addr('plain'), recap('plain'));
		cache.putReady(addr('narrow'), {
			...scoped('narrow', 'glass'),
			scope: { field: 'material', active: 'glass', options: [options[0]!] }
		});
		url.scope = 'plastic';
		await cache.showActiveScope();
		expect(fetch).not.toHaveBeenCalled();

		await cache.revalidateAll();
		const sent = Object.fromEntries(fetch.mock.calls.map(([req]) => [req.taskId, req.scope]));
		expect(sent).toEqual({ plain: undefined, narrow: 'glass' });
		cache.dispose();
	});

	test('unknown URL key is sent raw first, then resolves to the first tab', async () => {
		const fetch = scopedPort();
		const { cache, url } = setup(fetch);
		url.scope = 'nope';
		const a = addr('a');
		cache.enqueue([a]);
		await vi.waitFor(() => expect(cache.get(taskAddressKey(a))?.status).toBe('ready'));
		expect(fetch.mock.calls[0]?.[0].scope).toBe('nope');

		await cache.showActiveScope();
		expect(fetch).toHaveBeenCalledTimes(1);
		await cache.revalidateAll();
		expect(fetch.mock.calls[1]?.[0].scope).toBe('glass');
		cache.dispose();
	});
});

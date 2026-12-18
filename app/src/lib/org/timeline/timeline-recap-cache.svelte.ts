import { createContext } from 'svelte';
import { SvelteMap, SvelteSet } from 'svelte/reactivity';

import { createHttpTaskRecapPort } from '../http-task-recap-port.js';
import { recapPageRequest } from '../recap-pager.js';
import { taskAddressKey, type TaskAddress } from '../task-address.js';
import {
	EMPTY_TASK_RECAP_TABLE,
	TaskRecapError,
	type TaskRecapPort,
	type TaskRecapRequest,
	type TaskRecapTable
} from '../task-recap-port.js';
import { FetchWaiters, joinFetches } from './fetch-waiters.js';

export type TimelineRecapEntryStatus = 'idle' | 'loading' | 'ready' | 'error';

export type TimelineRecapEntry = {
	key: string;
	address: TaskAddress;
	status: TimelineRecapEntryStatus;
	table: TaskRecapTable;
	error: string | null;
	/** Page asked for but not landed; a revalidate in between must fetch it, not `table.offset`. */
	pendingOffset: number | null;
	/** Scope tab asked for but not landed; null = use `table.scope.active`. */
	pendingScope: string | null;
};

export type TimelineRecapCacheOptions = {
	taskRecap?: TaskRecapPort;
	/** Parallel GET /api/org/task-recap cap after shell paint. */
	concurrency?: number;
};

const DEFAULT_CONCURRENCY = 5;

/**
 * Address-keyed task-recap cache with a bounded parallel preload queue.
 * Abort in-flight work on scope change / dispose. HTTP 404 / empty table → ready empty.
 * Each entry holds one RECAP_PAGE_SIZE page; `table.offset` is the page shown.
 */
export class TimelineRecapCache {
	readonly taskRecapPort: TaskRecapPort;
	readonly concurrency: number;

	/** Reactive snapshot of cache entries (reassigned, not deeply mutated). */
	entries = $state.raw<Record<string, TimelineRecapEntry>>({});

	#scopeKey = '';
	#queue: TaskAddress[] = [];
	#queued = new SvelteSet<string>();
	#inflight = 0;
	#gen = 0;
	#controllers = new SvelteMap<string, AbortController>();
	/** Survives beginScope once (Play→instance soft-nav). */
	#carryReady: TimelineRecapEntry[] = [];
	#waiters = new FetchWaiters();

	constructor(options: TimelineRecapCacheOptions = {}) {
		this.taskRecapPort = options.taskRecap ?? createHttpTaskRecapPort();
		this.concurrency = Math.max(1, options.concurrency ?? DEFAULT_CONCURRENCY);
	}

	get(key: string): TimelineRecapEntry | undefined {
		return this.entries[key];
	}

	/** Abort prior scope, clear queue; re-apply staged putReady carry. */
	beginScope(scopeKey: string): void {
		if (this.#scopeKey === scopeKey) return;
		this.#abortAll();
		this.#scopeKey = scopeKey;
		this.#queue = [];
		this.#queued.clear();
		const carried = this.#carryReady;
		this.#carryReady = [];
		const next: Record<string, TimelineRecapEntry> = {};
		for (const entry of carried) {
			next[entry.key] = entry;
		}
		this.entries = next;
	}

	/** Enqueue addresses not yet ready/loading/error; pump up to concurrency. */
	enqueue(addrs: TaskAddress[]): void {
		for (const addr of addrs) {
			const key = taskAddressKey(addr);
			const existing = this.entries[key];
			if (
				existing?.status === 'ready' ||
				existing?.status === 'loading' ||
				existing?.status === 'error'
			) {
				continue;
			}
			if (this.#queued.has(key)) continue;
			this.#queued.add(key);
			this.#queue.push(addr);
			this.#setEntry({
				key,
				address: addr,
				status: 'idle',
				table: EMPTY_TASK_RECAP_TABLE,
				error: null,
				pendingOffset: null,
				pendingScope: null
			});
		}
		this.#pump();
	}

	/** Seed after Commit — skips network for this address. */
	putReady(addr: TaskAddress, table: TaskRecapTable): void {
		const key = taskAddressKey(addr);
		this.#dropInflight(key);
		const entry: TimelineRecapEntry = {
			key,
			address: addr,
			status: 'ready',
			table,
			error: null,
			pendingOffset: null,
			pendingScope: null
		};
		this.#setEntry(entry);
		this.#carryReady = this.#carryReady.filter((e) => e.key !== key);
		this.#carryReady.push(entry);
	}

	/** Lab / test seed — loading without enqueueing a fetch. */
	putLoading(addr: TaskAddress): void {
		const key = taskAddressKey(addr);
		this.#dropInflight(key);
		this.#carryReady = this.#carryReady.filter((e) => e.key !== key);
		this.#setEntry({
			key,
			address: addr,
			status: 'loading',
			table: EMPTY_TASK_RECAP_TABLE,
			error: null,
			pendingOffset: null,
			pendingScope: null
		});
	}

	/** Lab / test seed — error without enqueueing a fetch. */
	putError(addr: TaskAddress, message: string): void {
		const key = taskAddressKey(addr);
		this.#dropInflight(key);
		this.#carryReady = this.#carryReady.filter((e) => e.key !== key);
		this.#setEntry({
			key,
			address: addr,
			status: 'error',
			table: EMPTY_TASK_RECAP_TABLE,
			error: message,
			pendingOffset: null,
			pendingScope: null
		});
	}

	/**
	 * Background refetch of ready tables; old rows stay visible until the new
	 * table lands. Error entries restart through the preload queue. Resolves when
	 * every fetch started in this wave settles (including abort / gen-discard).
	 */
	revalidateAll(): Promise<void> {
		const pending: Promise<void>[] = [];
		for (const entry of Object.values(this.entries)) {
			if (entry.status === 'ready') {
				pending.push(this.#revalidateOne(entry.address, entry.key));
			} else if (entry.status === 'error') {
				pending.push(this.#restartFetch(entry.address));
			}
		}
		return joinFetches(pending);
	}

	/**
	 * Soft-fetch the page starting at `offset` for a ready entry; current rows
	 * stay painted until it lands. Resolves when the fetch settles.
	 */
	showPage(addr: TaskAddress, offset: number): Promise<void> {
		const key = taskAddressKey(addr);
		const current = this.entries[key];
		if (current?.status !== 'ready') return Promise.resolve();
		this.#setEntry({ ...current, pendingOffset: Math.max(0, offset) });
		return this.#revalidateOne(current.address, key);
	}

	/**
	 * Soft-fetch scope tab (offset 0); current rows stay painted until it lands.
	 * No-op when that scope is already shown at page 0 with nothing pending.
	 */
	showScope(addr: TaskAddress, scope: string): Promise<void> {
		const key = taskAddressKey(addr);
		const current = this.entries[key];
		if (current?.status !== 'ready') return Promise.resolve();
		const active = current.pendingScope ?? current.table.scope?.active;
		if (
			active === scope &&
			this.#pageOffset(key) === 0 &&
			(current.pendingScope === null || current.pendingScope === scope) &&
			(current.pendingScope === scope || current.pendingOffset === null)
		) {
			return Promise.resolve();
		}
		this.#setEntry({ ...current, pendingScope: scope, pendingOffset: 0 });
		return this.#revalidateOne(current.address, key);
	}

	/**
	 * showPage(addr, 0) unless page 0 is already shown or pending. Decides from
	 * offsets, not rows: the shown rows may predate the Commit being looked for.
	 */
	showFirstPage(addr: TaskAddress): Promise<void> {
		const key = taskAddressKey(addr);
		const offset = this.#pageOffset(key);
		if (offset === 0) return Promise.resolve();
		return this.showPage(addr, 0);
	}

	invalidate(key: string): void {
		this.#controllers.get(key)?.abort();
		this.#controllers.delete(key);
		this.#queued.delete(key);
		this.#queue = this.#queue.filter((a) => taskAddressKey(a) !== key);
		this.#waiters.settle(key);
		const next = { ...this.entries };
		delete next[key];
		this.entries = next;
	}

	dispose(): void {
		this.#abortAll();
		this.#scopeKey = '';
		this.#queue = [];
		this.#queued.clear();
		this.entries = {};
	}

	#abortAll(): void {
		this.#gen += 1;
		for (const ac of this.#controllers.values()) {
			ac.abort();
		}
		this.#controllers.clear();
		this.#clearAllPending();
		this.#inflight = 0;
		this.#waiters.settleAll();
	}

	#dropInflight(key: string): void {
		this.#controllers.get(key)?.abort();
		this.#controllers.delete(key);
		this.#clearPending(key);
		this.#queued.delete(key);
		this.#queue = this.#queue.filter((a) => taskAddressKey(a) !== key);
		this.#waiters.settle(key);
	}

	#setEntry(entry: TimelineRecapEntry): void {
		this.entries = { ...this.entries, [entry.key]: entry };
	}

	#pageOffset(key: string): number {
		const entry = this.entries[key];
		return entry?.pendingOffset ?? entry?.table.offset ?? 0;
	}

	#pageScope(key: string): string | undefined {
		const entry = this.entries[key];
		if (!entry) return undefined;
		if (entry.pendingScope !== null) return entry.pendingScope;
		return entry.table.scope?.active;
	}

	#clearPending(key: string): void {
		const entry = this.entries[key];
		if (entry && (entry.pendingOffset != null || entry.pendingScope !== null)) {
			this.#setEntry({ ...entry, pendingOffset: null, pendingScope: null });
		}
	}

	#clearAllPending(): void {
		const next = { ...this.entries };
		let changed = false;
		for (const [k, entry] of Object.entries(next)) {
			if (entry.pendingOffset != null || entry.pendingScope !== null) {
				next[k] = { ...entry, pendingOffset: null, pendingScope: null };
				changed = true;
			}
		}
		if (changed) this.entries = next;
	}

	#request(addr: TaskAddress, offset: number): TaskRecapRequest {
		const key = taskAddressKey(addr);
		const entry = this.entries[key];
		const total = entry?.status === 'ready' ? entry.table.total : undefined;
		return recapPageRequest(addr, offset, total, this.#pageScope(key));
	}

	#settlePending(key: string, offset: number, scope: string | undefined): void {
		const entry = this.entries[key];
		if (!entry) return;
		if (entry.pendingOffset === null && entry.pendingScope === null) return;
		if (entry.pendingOffset !== null && entry.pendingOffset !== offset) return;
		if (entry.pendingScope !== null && entry.pendingScope !== scope) return;
		this.#setEntry({ ...entry, pendingOffset: null, pendingScope: null });
	}

	/**
	 * Skeleton restart via the preload queue so revalidate waves stay joinable
	 * without exceeding concurrency.
	 */
	#restartFetch(addr: TaskAddress): Promise<void> {
		const key = taskAddressKey(addr);
		this.#controllers.get(key)?.abort();
		this.#controllers.delete(key);
		this.#queued.delete(key);
		this.#queue = this.#queue.filter((a) => taskAddressKey(a) !== key);
		this.#carryReady = this.#carryReady.filter((e) => e.key !== key);
		this.#setEntry({
			key,
			address: addr,
			status: 'loading',
			table: EMPTY_TASK_RECAP_TABLE,
			error: null,
			pendingOffset: null,
			pendingScope: null
		});
		this.#queued.add(key);
		this.#queue.push(addr);
		const done = this.#waiters.wait(key);
		this.#pump();
		return done;
	}

	#pump(): void {
		while (this.#inflight < this.concurrency && this.#queue.length > 0) {
			const addr = this.#queue.shift();
			if (!addr) break;
			const key = taskAddressKey(addr);
			this.#queued.delete(key);
			const existing = this.entries[key];
			if (existing?.status === 'ready') continue;
			void this.#fetchOne(addr, key);
		}
	}

	async #revalidateOne(addr: TaskAddress, key: string): Promise<void> {
		const gen = this.#gen;
		this.#controllers.get(key)?.abort();
		const ac = new AbortController();
		this.#controllers.set(key, ac);
		const offset = this.#pageOffset(key);
		const scope = this.#pageScope(key);

		try {
			const table = await this.taskRecapPort.fetch(this.#request(addr, offset));
			if (gen !== this.#gen || ac.signal.aborted) return;
			this.#settlePending(key, offset, scope);
			const current = this.entries[key];
			if (current?.status !== 'ready') return;
			this.#setEntry({ ...current, table, error: null });
		} catch (err) {
			if (gen !== this.#gen || ac.signal.aborted) return;
			this.#settlePending(key, offset, scope);
			if (err instanceof TaskRecapError && err.status === 404) {
				const current = this.entries[key];
				if (current?.status !== 'ready') return;
				this.#setEntry({ ...current, table: EMPTY_TASK_RECAP_TABLE, error: null });
				return;
			}
			/* keep old table on any other failure */
		} finally {
			if (this.#controllers.get(key) === ac) this.#controllers.delete(key);
		}
	}

	async #fetchOne(addr: TaskAddress, key: string): Promise<void> {
		const gen = this.#gen;
		const waiters = this.#waiters.take(key);
		const ac = new AbortController();
		this.#controllers.set(key, ac);
		this.#inflight += 1;
		this.#setEntry({
			key,
			address: addr,
			status: 'loading',
			table: EMPTY_TASK_RECAP_TABLE,
			error: null,
			pendingOffset: null,
			pendingScope: null
		});

		try {
			const table = await this.taskRecapPort.fetch(this.#request(addr, 0));
			if (gen !== this.#gen || ac.signal.aborted) return;
			this.#setEntry({
				key,
				address: addr,
				status: 'ready',
				table,
				error: null,
				pendingOffset: null,
				pendingScope: null
			});
		} catch (err) {
			if (gen !== this.#gen || ac.signal.aborted) return;
			if (err instanceof TaskRecapError && err.status === 404) {
				this.#setEntry({
					key,
					address: addr,
					status: 'ready',
					table: EMPTY_TASK_RECAP_TABLE,
					error: null,
					pendingOffset: null,
					pendingScope: null
				});
				return;
			}
			const message = err instanceof Error ? err.message : String(err);
			this.#setEntry({
				key,
				address: addr,
				status: 'error',
				table: EMPTY_TASK_RECAP_TABLE,
				error: message,
				pendingOffset: null,
				pendingScope: null
			});
		} finally {
			if (this.#controllers.get(key) === ac) this.#controllers.delete(key);
			this.#inflight = Math.max(0, this.#inflight - 1);
			for (const resolve of waiters) resolve();
			if (gen === this.#gen) this.#pump();
		}
	}
}

export function createTimelineRecapCache(
	options: TimelineRecapCacheOptions = {}
): TimelineRecapCache {
	return new TimelineRecapCache(options);
}

/** Process-wide timeline recap cache so soft-nav keeps ready entries. */
export const timelineRecapCache = createTimelineRecapCache();

const [getTimelineRecapCacheOrThrow, setTimelineRecapCache, hasTimelineRecapCache] =
	createContext<TimelineRecapCache>();

export { setTimelineRecapCache };

/** Prefer an injected cache; otherwise the process-wide singleton. */
export function resolveTimelineRecapCache(ctx: TimelineRecapCache | undefined): TimelineRecapCache {
	return ctx ?? timelineRecapCache;
}

/** Context cache when set; otherwise the process-wide singleton (prod timeline). */
export function getTimelineRecapCache(): TimelineRecapCache {
	return resolveTimelineRecapCache(
		hasTimelineRecapCache() ? getTimelineRecapCacheOrThrow() : undefined
	);
}

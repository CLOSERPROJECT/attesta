import { createContext } from 'svelte';
import { SvelteMap, SvelteSet } from 'svelte/reactivity';

import { createHttpTaskRecapPort } from '../http-task-recap-port.js';
import { recapPageRequest } from '../recap-pager.js';
import { resolveActiveScope, scopeFromLocation } from '../scope-options.js';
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
};

export type TimelineRecapCacheOptions = {
	taskRecap?: TaskRecapPort;
	/** Parallel GET /api/org/task-recap cap after shell paint. */
	concurrency?: number;
	/** Raw Scope key asked for an address, read at request time; default `?scope=`. */
	scopeReader?: (addr: TaskAddress) => string | null;
};

const DEFAULT_CONCURRENCY = 5;

/**
 * Address-keyed task-recap cache with a bounded parallel preload queue.
 * Abort in-flight work on scope change / dispose. HTTP 404 / empty table → ready empty.
 * Each entry holds one RECAP_PAGE_SIZE page; `table.offset` is the page shown.
 * Every request carries the Scope tab the reader asks for, so a first paint never
 * fetches the default tab; tables of other tabs are parked for instant switch-back.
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

	#scopeReader: (addr: TaskAddress) => string | null;
	/** Address key → Scope tab → last table shown there; stale after any Domain change. */
	#parked = new Map<string, Map<string, TaskRecapTable>>();
	/** Address key → Scope tab being fetched by showActiveScope. */
	#scopeFetches = new SvelteMap<string, string>();

	constructor(options: TimelineRecapCacheOptions = {}) {
		this.taskRecapPort = options.taskRecap ?? createHttpTaskRecapPort();
		this.concurrency = Math.max(1, options.concurrency ?? DEFAULT_CONCURRENCY);
		this.#scopeReader = options.scopeReader ?? (() => scopeFromLocation());
	}

	get(key: string): TimelineRecapEntry | undefined {
		return this.entries[key];
	}

	/** Abort prior scope, clear queue; re-apply staged putReady carry. */
	beginScope(scopeKey: string): void {
		if (this.#scopeKey === scopeKey) return;
		this.#abortAll();
		this.#forgetScopes();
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
				pendingOffset: null
			});
		}
		this.#pump();
	}

	/** Seed after Commit — skips network for this address. */
	putReady(addr: TaskAddress, table: TaskRecapTable): void {
		const key = taskAddressKey(addr);
		this.#dropInflight(key);
		this.#forgetScopes(key);
		const entry: TimelineRecapEntry = {
			key,
			address: addr,
			status: 'ready',
			table,
			error: null,
			pendingOffset: null
		};
		this.#setEntry(entry);
		this.#carryReady = this.#carryReady.filter((e) => e.key !== key);
		this.#carryReady.push(entry);
	}

	/** Lab / test seed — loading without enqueueing a fetch. */
	putLoading(addr: TaskAddress): void {
		const key = taskAddressKey(addr);
		this.#dropInflight(key);
		this.#forgetScopes(key);
		this.#carryReady = this.#carryReady.filter((e) => e.key !== key);
		this.#setEntry({
			key,
			address: addr,
			status: 'loading',
			table: EMPTY_TASK_RECAP_TABLE,
			error: null,
			pendingOffset: null
		});
	}

	/** Lab / test seed — error without enqueueing a fetch. */
	putError(addr: TaskAddress, message: string): void {
		const key = taskAddressKey(addr);
		this.#dropInflight(key);
		this.#forgetScopes(key);
		this.#carryReady = this.#carryReady.filter((e) => e.key !== key);
		this.#setEntry({
			key,
			address: addr,
			status: 'error',
			table: EMPTY_TASK_RECAP_TABLE,
			error: message,
			pendingOffset: null
		});
	}

	/**
	 * Background refetch of ready tables; old rows stay visible until the new
	 * table lands. Error entries restart through the preload queue. Resolves when
	 * every fetch started in this wave settles (including abort / gen-discard).
	 */
	revalidateAll(): Promise<void> {
		this.#parked.clear();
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
	 * Bring every ready Scoped table to the tab the reader now asks for: no-op
	 * when shown or in flight, swap in a parked table, else soft-fetch page 0
	 * with the current rows still painted. Resolves when started fetches settle.
	 */
	showActiveScope(): Promise<void> {
		const pending: Promise<void>[] = [];
		for (const entry of Object.values(this.entries)) {
			if (entry.status !== 'ready' || !entry.table.scope) continue;
			const { key, address } = entry;
			const shown = entry.table.scope.active;
			const target = resolveActiveScope(entry.table.scope.options, this.#scopeReader(address));
			const fetching = this.#scopeFetches.get(key);
			if (fetching === target || (fetching === undefined && shown === target)) continue;
			if (shown === target) {
				this.#cancelScopeFetch(key);
				this.#parked.get(key)?.delete(target);
				this.#setEntry({ ...entry, pendingOffset: null });
				continue;
			}
			const parked = this.#parked.get(key) ?? new Map<string, TaskRecapTable>();
			this.#parked.set(key, parked);
			parked.set(shown, entry.table);
			const table = parked.get(target);
			if (table) {
				this.#cancelScopeFetch(key);
				parked.delete(target);
				this.#setEntry({ ...entry, table, pendingOffset: null });
				continue;
			}
			this.#scopeFetches.set(key, target);
			this.#setEntry({ ...entry, pendingOffset: 0 });
			pending.push(this.#revalidateOne(address, key));
		}
		return joinFetches(pending);
	}

	/** True while showActiveScope's fetch for this address has not landed. */
	scopeLoading(addr: TaskAddress): boolean {
		return this.#scopeFetches.has(taskAddressKey(addr));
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
		this.#forgetScopes(key);
		const next = { ...this.entries };
		delete next[key];
		this.entries = next;
	}

	dispose(): void {
		this.#abortAll();
		this.#forgetScopes();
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

	/**
	 * Before any table: the raw reader key (server clamps unknown keys). After
	 * one: resolved against its options, so a page-wide key a Task lacks maps to
	 * its first tab instead of a refetch; no Scope once an unscoped table landed.
	 */
	#requestScope(key: string, addr: TaskAddress): string | undefined {
		const entry = this.entries[key];
		const raw = this.#scopeReader(addr);
		if (entry?.status !== 'ready') return raw ?? undefined;
		const scope = entry.table.scope;
		return scope ? resolveActiveScope(scope.options, raw) : undefined;
	}

	#cancelScopeFetch(key: string): void {
		this.#scopeFetches.delete(key);
		this.#controllers.get(key)?.abort();
		this.#controllers.delete(key);
	}

	#forgetScopes(key?: string): void {
		if (key === undefined) {
			this.#parked.clear();
			this.#scopeFetches.clear();
			return;
		}
		this.#parked.delete(key);
		this.#scopeFetches.delete(key);
	}

	#clearPending(key: string): void {
		const entry = this.entries[key];
		if (entry && entry.pendingOffset != null) {
			this.#setEntry({ ...entry, pendingOffset: null });
		}
	}

	#clearAllPending(): void {
		const next = { ...this.entries };
		let changed = false;
		for (const [k, entry] of Object.entries(next)) {
			if (entry.pendingOffset != null) {
				next[k] = { ...entry, pendingOffset: null };
				changed = true;
			}
		}
		if (changed) this.entries = next;
	}

	#request(addr: TaskAddress, offset: number): TaskRecapRequest {
		const key = taskAddressKey(addr);
		const entry = this.entries[key];
		const total = entry?.status === 'ready' ? entry.table.total : undefined;
		return recapPageRequest(addr, offset, total, this.#requestScope(key, addr));
	}

	#settlePending(key: string, offset: number): void {
		const entry = this.entries[key];
		if (entry?.pendingOffset == null || entry.pendingOffset !== offset) return;
		this.#setEntry({ ...entry, pendingOffset: null });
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
			pendingOffset: null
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

		try {
			const table = await this.taskRecapPort.fetch(this.#request(addr, offset));
			if (gen !== this.#gen || ac.signal.aborted) return;
			this.#settlePending(key, offset);
			const current = this.entries[key];
			if (current?.status !== 'ready') return;
			this.#setEntry({ ...current, table, error: null });
		} catch (err) {
			if (gen !== this.#gen || ac.signal.aborted) return;
			this.#settlePending(key, offset);
			if (err instanceof TaskRecapError && err.status === 404) {
				const current = this.entries[key];
				if (current?.status !== 'ready') return;
				this.#setEntry({ ...current, table: EMPTY_TASK_RECAP_TABLE, error: null });
				return;
			}
			/* keep old table on any other failure */
		} finally {
			if (this.#controllers.get(key) === ac) {
				this.#controllers.delete(key);
				this.#scopeFetches.delete(key);
			}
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
			pendingOffset: null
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
				pendingOffset: null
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
					pendingOffset: null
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
				pendingOffset: null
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

import { createContext } from 'svelte';
import { SvelteMap } from 'svelte/reactivity';

import { createHttpTaskRecapPort } from '../http-task-recap-port.js';
import { resolveActiveScope, scopeFromLocation } from '../scope-options.js';
import { taskAddressKey, wireJobInstanceId, type TaskAddress } from '../task-address.js';
import {
	EMPTY_TASK_RECAP_TABLE,
	TaskRecapError,
	type TaskRecapPort,
	type TaskRecapRequest,
	type TaskRecapTable
} from '../task-recap-port.js';
import { joinFetches } from './fetch-waiters.js';
import { PreloadCache } from './preload-cache.svelte.js';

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

function recapEntry(
	addr: TaskAddress,
	key: string,
	status: TimelineRecapEntryStatus,
	table: TaskRecapTable = EMPTY_TASK_RECAP_TABLE,
	error: string | null = null
): TimelineRecapEntry {
	return { key, address: addr, status, table, error, pendingOffset: null };
}

/**
 * Address-keyed task-recap cache over the shared preload queue.
 * HTTP 404 / empty table → ready empty.
 * Each entry holds one server-sized page; `table.offset` is the page shown.
 * Every request carries the Scope tab the reader asks for, so a first paint never
 * fetches the default tab; tables of other tabs are parked for instant switch-back.
 */
export class TimelineRecapCache {
	readonly taskRecapPort: TaskRecapPort;
	readonly concurrency: number;

	#cache: PreloadCache<TimelineRecapEntry, TaskRecapTable>;
	#scopeReader: (addr: TaskAddress) => string | null;
	/** Address key → Scope tab → last table shown there; stale after any Domain change. */
	#parked = new Map<string, Map<string, TaskRecapTable>>();
	/** Address key → Scope tab being fetched by showActiveScope. */
	#scopeFetches = new SvelteMap<string, string>();

	constructor(options: TimelineRecapCacheOptions = {}) {
		this.taskRecapPort = options.taskRecap ?? createHttpTaskRecapPort();
		this.concurrency = Math.max(1, options.concurrency ?? DEFAULT_CONCURRENCY);
		this.#scopeReader = options.scopeReader ?? (() => scopeFromLocation());
		this.#cache = new PreloadCache<TimelineRecapEntry, TaskRecapTable>(
			{
				key: taskAddressKey,
				fetch: (addr) => this.taskRecapPort.fetch(this.#request(addr, 0)),
				idle: (addr, key) => recapEntry(addr, key, 'idle'),
				loading: (addr, key) => recapEntry(addr, key, 'loading'),
				ready: (addr, key, table) => recapEntry(addr, key, 'ready', table),
				failed: (addr, key, err) =>
					err instanceof TaskRecapError && err.status === 404
						? recapEntry(addr, key, 'ready')
						: recapEntry(
								addr,
								key,
								'error',
								EMPTY_TASK_RECAP_TABLE,
								err instanceof Error ? err.message : String(err)
							)
			},
			this.concurrency
		);
	}

	/** Reactive snapshot of cache entries (reassigned, not deeply mutated). */
	get entries(): Record<string, TimelineRecapEntry> {
		return this.#cache.entries;
	}

	get(key: string): TimelineRecapEntry | undefined {
		return this.#cache.get(key);
	}

	/** Abort the prior stream, clear queue; re-apply staged putReady carry. */
	beginStream(streamKey: string): void {
		if (!this.#cache.beginStream(streamKey)) return;
		this.#forgetScopes();
	}

	enqueue(addrs: TaskAddress[]): void {
		this.#cache.enqueue(addrs);
	}

	/** Seed after Commit — skips network for this address. */
	putReady(addr: TaskAddress, table: TaskRecapTable): void {
		const key = taskAddressKey(addr);
		this.#cache.drop(key);
		this.#forgetScopes(key);
		const entry = recapEntry(addr, key, 'ready', table);
		this.#cache.set(entry);
		this.#cache.carry(entry);
	}

	/** Lab / test seed — loading without enqueueing a fetch. */
	putLoading(addr: TaskAddress): void {
		const key = taskAddressKey(addr);
		this.#cache.drop(key);
		this.#forgetScopes(key);
		this.#cache.uncarry(key);
		this.#cache.set(recapEntry(addr, key, 'loading'));
	}

	/** Lab / test seed — error without enqueueing a fetch. */
	putError(addr: TaskAddress, message: string): void {
		const key = taskAddressKey(addr);
		this.#cache.drop(key);
		this.#forgetScopes(key);
		this.#cache.uncarry(key);
		this.#cache.set(recapEntry(addr, key, 'error', EMPTY_TASK_RECAP_TABLE, message));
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
				pending.push(this.#cache.restart(entry.address));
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
		const current = this.#cache.get(key);
		if (current?.status !== 'ready') return Promise.resolve();
		this.#cache.set({ ...current, pendingOffset: Math.max(0, offset) });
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
				this.#cache.set({ ...entry, pendingOffset: null });
				continue;
			}
			const parked = this.#parked.get(key) ?? new Map<string, TaskRecapTable>();
			this.#parked.set(key, parked);
			parked.set(shown, entry.table);
			const table = parked.get(target);
			if (table) {
				this.#cancelScopeFetch(key);
				parked.delete(target);
				this.#cache.set({ ...entry, table, pendingOffset: null });
				continue;
			}
			this.#scopeFetches.set(key, target);
			this.#cache.set({ ...entry, pendingOffset: 0 });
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
		this.#forgetScopes(key);
		this.#cache.invalidate(key);
	}

	dispose(): void {
		this.#cache.dispose();
		this.#forgetScopes();
	}

	#pageOffset(key: string): number {
		const entry = this.#cache.get(key);
		return entry?.pendingOffset ?? entry?.table.offset ?? 0;
	}

	/**
	 * Before any table: the raw reader key (server clamps unknown keys). After
	 * one: resolved against its options, so a page-wide key a Task lacks maps to
	 * its first tab instead of a refetch; no Scope once an unscoped table landed.
	 */
	#requestScope(key: string, addr: TaskAddress): string | undefined {
		const entry = this.#cache.get(key);
		const raw = this.#scopeReader(addr);
		if (entry?.status !== 'ready') return raw ?? undefined;
		const scope = entry.table.scope;
		return scope ? resolveActiveScope(scope.options, raw) : undefined;
	}

	#cancelScopeFetch(key: string): void {
		this.#scopeFetches.delete(key);
		this.#cache.abort(key);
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

	#request(addr: TaskAddress, offset: number): TaskRecapRequest {
		const scope = this.#requestScope(taskAddressKey(addr), addr);
		return {
			stream: addr.stream,
			instance: addr.instance || undefined,
			jobId: addr.jobId,
			taskId: addr.taskId,
			jobInstanceId: wireJobInstanceId(addr),
			offset,
			...(scope !== undefined ? { scope } : {})
		};
	}

	#settlePending(key: string, offset: number): void {
		const entry = this.#cache.get(key);
		if (entry?.pendingOffset == null || entry.pendingOffset !== offset) return;
		this.#cache.set({ ...entry, pendingOffset: null });
	}

	/** A 404 empties the table; any other failure keeps the old one. */
	#revalidateOne(addr: TaskAddress, key: string): Promise<void> {
		const offset = this.#pageOffset(key);
		return this.#cache.refetch(
			key,
			() => this.taskRecapPort.fetch(this.#request(addr, offset)),
			(result) => {
				// Landed means this fetch still owned the key, so its Scope switch is over.
				this.#scopeFetches.delete(key);
				this.#settlePending(key, offset);
				const current = this.#cache.get(key);
				if (current?.status !== 'ready') return;
				if (result.ok) {
					this.#cache.set({ ...current, table: result.value, error: null });
				} else if (result.error instanceof TaskRecapError && result.error.status === 404) {
					this.#cache.set({ ...current, table: EMPTY_TASK_RECAP_TABLE, error: null });
				}
			}
		);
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

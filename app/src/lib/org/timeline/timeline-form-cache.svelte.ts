import { SvelteMap, SvelteSet } from 'svelte/reactivity';

import type { TaskFormBundle } from '../form/task-form-bundle.js';
import { createHttpTaskFormPort } from '../http-task-form-port.js';
import { taskAddressKey, wireJobInstanceId, type TaskAddress } from '../task-address.js';
import type { TaskFormPort } from '../task-form-port.js';
import { FetchWaiters, joinFetches } from './fetch-waiters.js';

export type TimelineFormEntryStatus = 'idle' | 'loading' | 'ready' | 'error';

export type TimelineFormEntry = {
	key: string;
	address: TaskAddress;
	status: TimelineFormEntryStatus;
	bundle: TaskFormBundle | null;
	error: string | null;
	/**
	 * Form draft identity for this address. Advances when a Domain Commit refresh
	 * lands a new ready bundle (or on beginFreshDraft remount-only) so the embed
	 * remounts against a cleared draft bag. Pre-submit composer open/close does not
	 * change this.
	 */
	draftGeneration: number;
	/** Newer bundle is waiting (open form held); see acceptStale. */
	stale?: boolean;
};

export type TimelineFormCacheOptions = {
	taskForm?: TaskFormPort;
	/** Parallel GET /api/org/task-form cap after shell paint. */
	concurrency?: number;
};

export type TimelineFormScopeOptions = {
	/** BootPreview schema forms (`preview=1`); ignored when address has instance. */
	preview?: boolean;
};

const DEFAULT_CONCURRENCY = 5;

/**
 * Address-keyed form bundle cache with a bounded parallel preload queue.
 * Abort in-flight work on scope change / dispose. Put ready bundles from
 * Commit `nextTaskFormBundle` to avoid a double-fetch.
 */
export class TimelineFormCache {
	readonly taskFormPort: TaskFormPort;
	readonly concurrency: number;

	/** Reactive snapshot of cache entries (reassigned, not deeply mutated). */
	entries = $state.raw<Record<string, TimelineFormEntry>>({});

	#scopeKey = '';
	#preview = false;
	#queue: TaskAddress[] = [];
	#queued = new SvelteSet<string>();
	#inflight = 0;
	#gen = 0;
	#controllers = new SvelteMap<string, AbortController>();
	/** Survives beginScope once (Play→instance soft-nav). */
	#carryReady: TimelineFormEntry[] = [];
	/** Keys that should advance draftGeneration when their next fetch becomes ready. */
	#bumpDraftOnReady = new SvelteSet<string>();
	#pendingBundles = new SvelteMap<string, TaskFormBundle>();
	#waiters = new FetchWaiters();

	constructor(options: TimelineFormCacheOptions = {}) {
		this.taskFormPort = options.taskForm ?? createHttpTaskFormPort();
		this.concurrency = Math.max(1, options.concurrency ?? DEFAULT_CONCURRENCY);
	}

	get(key: string): TimelineFormEntry | undefined {
		return this.entries[key];
	}

	/** Abort prior scope, clear queue; re-apply staged putReady carry. */
	beginScope(scopeKey: string, opts?: TimelineFormScopeOptions): void {
		if (this.#scopeKey === scopeKey) return;
		this.#abortAll();
		this.#scopeKey = scopeKey;
		this.#preview = opts?.preview === true;
		this.#queue = [];
		this.#queued.clear();
		this.#bumpDraftOnReady.clear();
		this.#pendingBundles.clear();
		const carried = this.#carryReady;
		this.#carryReady = [];
		const next: Record<string, TimelineFormEntry> = {};
		for (const entry of carried) {
			next[entry.key] = entry;
		}
		this.entries = next;
	}

	#taskFormRequest(addr: TaskAddress) {
		return {
			stream: addr.stream,
			instance: addr.instance || undefined,
			preview: this.#preview && !addr.instance.trim() ? true : undefined,
			jobId: addr.jobId,
			taskId: addr.taskId,
			jobInstanceId: wireJobInstanceId(addr)
		};
	}

	/** Enqueue addresses not yet ready/loading; pump up to concurrency. */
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
				bundle: null,
				error: null,
				draftGeneration: 0
			});
		}
		this.#pump();
	}

	/** Seed from Commit follow-through — skips network for this address. */
	putReady(addr: TaskAddress, bundle: TaskFormBundle): void {
		const key = taskAddressKey(addr);
		this.#controllers.get(key)?.abort();
		this.#controllers.delete(key);
		this.#queued.delete(key);
		this.#pendingBundles.delete(key);
		this.#queue = this.#queue.filter((a) => taskAddressKey(a) !== key);
		this.#waiters.settle(key);
		const priorGen = this.entries[key]?.draftGeneration ?? 0;
		const entry: TimelineFormEntry = {
			key,
			address: addr,
			status: 'ready',
			bundle,
			error: null,
			draftGeneration: priorGen
		};
		this.#setEntry(entry);
		// Carry across the next beginScope (soft-nav remount).
		this.#carryReady = this.#carryReady.filter((e) => e.key !== key);
		this.#carryReady.push(entry);
	}

	/**
	 * Remount-only: advance draftGeneration while keeping the ready bundle.
	 * Prefer TimelineSession.domainChanged with a stay submitMany — that path drops
	 * stale bindings and refetches.
	 * No-op when the address is not cached (nothing to re-bind).
	 */
	beginFreshDraft(addr: TaskAddress): void {
		const key = taskAddressKey(addr);
		const existing = this.entries[key];
		if (!existing) return;
		const entry: TimelineFormEntry = {
			...existing,
			draftGeneration: existing.draftGeneration + 1
		};
		this.#setEntry(entry);
		if (entry.status === 'ready' && entry.bundle) {
			this.#carryReady = this.#carryReady.filter((e) => e.key !== key);
			this.#carryReady.push(entry);
		}
	}

	/**
	 * Stay submitMany after Domain Commit: every cached form bundle in the current
	 * scope may hold stale bindings.domain. Ready entries keep paint while
	 * refetching (always-open composer must not flash a skeleton), then swap the
	 * bundle and advance draftGeneration so Form remounts on a cleared draft +
	 * fresh chrome bindings. Error/loading entries hard-restart. Resolves when
	 * every fetch in the wave settles (including abort / gen-discard).
	 */
	refreshAllAfterDomainCommit(): Promise<void> {
		const pending: Promise<void>[] = [];
		for (const entry of Object.values(this.entries)) {
			if (entry.status === 'ready') {
				pending.push(this.#softRemountOne(entry.address, entry.key));
			} else if (entry.status === 'error' || entry.status === 'loading') {
				this.#bumpDraftOnReady.add(entry.key);
				pending.push(this.#restartFetch(entry.address));
			}
		}
		return joinFetches(pending);
	}

	/**
	 * Background refetch of ready bundles; nothing drops to a skeleton. When a fetch
	 * lands, hold(entry) decides: held → keep the mounted bundle, stash the new one,
	 * mark stale; otherwise swap the bundle in and call onSwap. Resolves when every
	 * fetch in the wave settles (including abort / gen-discard).
	 */
	revalidateAll(opts: {
		hold: (entry: TimelineFormEntry) => boolean;
		onSwap?: (addr: TaskAddress) => void;
	}): Promise<void> {
		const pending: Promise<void>[] = [];
		for (const entry of Object.values(this.entries)) {
			if (entry.status === 'ready') {
				pending.push(this.#revalidateOne(entry.address, entry.key, opts));
			} else if (entry.status === 'error' || entry.status === 'loading') {
				pending.push(this.#restartFetch(entry.address));
			}
		}
		return joinFetches(pending);
	}

	/** Operator accepted the stale notice: swap the stashed bundle or refetch. */
	acceptStale(key: string): void {
		const current = this.entries[key];
		if (!current?.stale) return;
		const pending = this.#pendingBundles.get(key);
		if (pending) {
			this.#pendingBundles.delete(key);
			const entry: TimelineFormEntry = {
				...current,
				bundle: pending,
				stale: false,
				draftGeneration: current.draftGeneration + 1
			};
			this.#setEntry(entry);
			if (this.#carryReady.some((e) => e.key === key)) {
				this.#carryReady = this.#carryReady.map((e) => (e.key === key ? entry : e));
			}
			return;
		}
		this.#bumpDraftOnReady.add(key);
		void this.#restartFetch(current.address);
	}

	invalidate(key: string): void {
		this.#controllers.get(key)?.abort();
		this.#controllers.delete(key);
		this.#queued.delete(key);
		this.#bumpDraftOnReady.delete(key);
		this.#pendingBundles.delete(key);
		this.#queue = this.#queue.filter((a) => taskAddressKey(a) !== key);
		this.#waiters.settle(key);
		const next = { ...this.entries };
		delete next[key];
		this.entries = next;
	}

	dispose(): void {
		this.#abortAll();
		this.#scopeKey = '';
		this.#preview = false;
		this.#queue = [];
		this.#queued.clear();
		this.#bumpDraftOnReady.clear();
		this.#pendingBundles.clear();
		this.entries = {};
	}

	#abortAll(): void {
		this.#gen += 1;
		for (const ac of this.#controllers.values()) {
			ac.abort();
		}
		this.#controllers.clear();
		this.#inflight = 0;
		this.#waiters.settleAll();
	}

	#setEntry(entry: TimelineFormEntry): void {
		this.entries = { ...this.entries, [entry.key]: entry };
	}

	/**
	 * Skeleton remount via the preload queue so Domain-change waves stay joinable
	 * without exceeding concurrency.
	 */
	#restartFetch(addr: TaskAddress): Promise<void> {
		const key = taskAddressKey(addr);
		this.#controllers.get(key)?.abort();
		this.#controllers.delete(key);
		this.#queued.delete(key);
		this.#pendingBundles.delete(key);
		this.#queue = this.#queue.filter((a) => taskAddressKey(a) !== key);
		this.#carryReady = this.#carryReady.filter((e) => e.key !== key);
		const draftGeneration = this.entries[key]?.draftGeneration ?? 0;
		this.#setEntry({
			key,
			address: addr,
			status: 'loading',
			bundle: null,
			error: null,
			draftGeneration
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

	/**
	 * Soft remount: keep ready paint while fetching, then swap + bump
	 * draftGeneration. Same network shape as #revalidateOne(hold:false), but
	 * always remounts Form onto a cleared draft when the fresh bundle lands.
	 */
	async #softRemountOne(addr: TaskAddress, key: string): Promise<void> {
		const gen = this.#gen;
		this.#controllers.get(key)?.abort();
		const ac = new AbortController();
		this.#controllers.set(key, ac);

		try {
			const bundle = await this.taskFormPort.fetch(this.#taskFormRequest(addr));
			if (gen !== this.#gen || ac.signal.aborted) return;
			const current = this.entries[key];
			if (current?.status !== 'ready') return;
			const entry: TimelineFormEntry = {
				...current,
				bundle,
				stale: false,
				draftGeneration: current.draftGeneration + 1
			};
			this.#setEntry(entry);
			if (this.#carryReady.some((e) => e.key === key)) {
				this.#carryReady = this.#carryReady.map((e) => (e.key === key ? entry : e));
			}
		} catch {
			if (gen !== this.#gen || ac.signal.aborted) return;
			// Keep prior ready paint — same as soft revalidate failure.
		} finally {
			if (this.#controllers.get(key) === ac) this.#controllers.delete(key);
		}
	}

	async #revalidateOne(
		addr: TaskAddress,
		key: string,
		opts: {
			hold: (entry: TimelineFormEntry) => boolean;
			onSwap?: (addr: TaskAddress) => void;
		}
	): Promise<void> {
		const gen = this.#gen;
		this.#controllers.get(key)?.abort();
		const ac = new AbortController();
		this.#controllers.set(key, ac);

		try {
			const bundle = await this.taskFormPort.fetch(this.#taskFormRequest(addr));
			if (gen !== this.#gen || ac.signal.aborted) return;
			const current = this.entries[key];
			if (current?.status !== 'ready') return;
			if (opts.hold(current)) {
				this.#pendingBundles.set(key, bundle);
				this.#setEntry({ ...current, stale: true });
			} else {
				const entry: TimelineFormEntry = { ...current, bundle, stale: false };
				this.#setEntry(entry);
				if (this.#carryReady.some((e) => e.key === key)) {
					this.#carryReady = this.#carryReady.map((e) => (e.key === key ? entry : e));
				}
				opts.onSwap?.(addr);
			}
		} catch {
			if (gen !== this.#gen || ac.signal.aborted) return;
			const current = this.entries[key];
			if (current?.status !== 'ready') return;
			if (opts.hold(current)) {
				this.#pendingBundles.delete(key);
				this.#setEntry({ ...current, stale: true });
			}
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
		const draftGeneration = this.entries[key]?.draftGeneration ?? 0;
		this.#setEntry({
			key,
			address: addr,
			status: 'loading',
			bundle: null,
			error: null,
			draftGeneration
		});

		try {
			const bundle = await this.taskFormPort.fetch(this.#taskFormRequest(addr));
			if (gen !== this.#gen || ac.signal.aborted) return;
			const priorGen = this.entries[key]?.draftGeneration ?? draftGeneration;
			const bump = this.#bumpDraftOnReady.has(key);
			if (bump) this.#bumpDraftOnReady.delete(key);
			const entry: TimelineFormEntry = {
				key,
				address: addr,
				status: 'ready',
				bundle,
				error: null,
				draftGeneration: bump ? priorGen + 1 : priorGen
			};
			this.#setEntry(entry);
			if (bump) {
				this.#carryReady = this.#carryReady.filter((e) => e.key !== key);
				this.#carryReady.push(entry);
			}
		} catch (err) {
			if (gen !== this.#gen || ac.signal.aborted) return;
			this.#bumpDraftOnReady.delete(key);
			const message = err instanceof Error ? err.message : String(err);
			this.#setEntry({
				key,
				address: addr,
				status: 'error',
				bundle: null,
				error: message,
				draftGeneration: this.entries[key]?.draftGeneration ?? draftGeneration
			});
		} finally {
			if (this.#controllers.get(key) === ac) this.#controllers.delete(key);
			this.#inflight = Math.max(0, this.#inflight - 1);
			for (const resolve of waiters) resolve();
			if (gen === this.#gen) this.#pump();
		}
	}
}

export function createTimelineFormCache(options: TimelineFormCacheOptions = {}): TimelineFormCache {
	return new TimelineFormCache(options);
}

/** Process-wide timeline cache so Play→instance soft-nav keeps ready bundles. */
export const timelineFormCache = createTimelineFormCache();

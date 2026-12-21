import { SvelteMap, SvelteSet } from 'svelte/reactivity';

import { sameTaskForm, type TaskFormBundle } from '../form/task-form-bundle.js';
import { createHttpTaskFormPort } from '../http-task-form-port.js';
import { wireJobInstanceId, type TaskAddress } from '../task-address.js';
import type { TaskFormPort } from '../task-form-port.js';
import { joinFetches } from './fetch-waiters.js';
import { PreloadCache } from './preload-cache.svelte.js';
import { embedBodyKey, type EmbedSeed } from './timeline-embed-open.svelte.js';

/** Address + optional seed for provisional form projection. */
export type FormCacheRef = {
	address: TaskAddress;
	seed: EmbedSeed;
};

export type TimelineFormEntryStatus = 'idle' | 'loading' | 'ready' | 'error';

export type TimelineFormEntry = {
	key: string;
	address: TaskAddress;
	/** `?seed.*` → projection seed (empty = unseeded; ≠ Commit jobInstanceId). */
	seed: EmbedSeed;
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
	/** Held as mounted while newer data exists; see acceptStale. */
	stale?: boolean;
	/** Held as mounted although the Task can no longer be submitted; see acceptStale. */
	unsubmittable?: boolean;
};

/** The mounted form is the operator's: it changes only when they accept, reset, commit or close it. */
export function isHeldForm(
	entry: Pick<TimelineFormEntry, 'stale' | 'unsubmittable'> | undefined
): boolean {
	return Boolean(entry?.stale || entry?.unsubmittable);
}

/** Asked when a fetch lands: true keeps the mounted form as it is. */
export type FormHold = (entry: TimelineFormEntry) => boolean;

export type TimelineFormCacheOptions = {
	taskForm?: TaskFormPort;
	/** Parallel GET /api/org/task-form cap after shell paint. */
	concurrency?: number;
};

export type TimelineFormStreamOptions = {
	/** BootPreview schema forms (`preview=1`); ignored when address has instance. */
	preview?: boolean;
};

const DEFAULT_CONCURRENCY = 5;

function normalizeSeed(seed?: EmbedSeed): EmbedSeed {
	if (!seed) return {};
	const out: EmbedSeed = {};
	for (const [k, v] of Object.entries(seed)) {
		if (k) out[k] = v;
	}
	return out;
}

export function formEntryKey(addr: TaskAddress, seed?: EmbedSeed): string {
	return embedBodyKey(addr, normalizeSeed(seed));
}

function formRef(address: TaskAddress, seed?: EmbedSeed): FormCacheRef {
	return { address, seed: normalizeSeed(seed) };
}

/**
 * Address (+ optional seed) form bundle cache over the shared preload queue.
 * Put ready bundles from Commit `nextTaskFormBundle` to avoid a double-fetch.
 */
export class TimelineFormCache {
	readonly taskFormPort: TaskFormPort;
	readonly concurrency: number;

	#cache: PreloadCache<TimelineFormEntry, TaskFormBundle, FormCacheRef>;
	#preview = false;
	/** Keys that should advance draftGeneration when their next fetch becomes ready. */
	#bumpDraftOnReady = new SvelteSet<string>();
	#pendingBundles = new SvelteMap<string, TaskFormBundle>();

	constructor(options: TimelineFormCacheOptions = {}) {
		this.taskFormPort = options.taskForm ?? createHttpTaskFormPort();
		this.concurrency = Math.max(1, options.concurrency ?? DEFAULT_CONCURRENCY);
		this.#cache = new PreloadCache<TimelineFormEntry, TaskFormBundle, FormCacheRef>(
			{
				key: (ref) => formEntryKey(ref.address, ref.seed),
				fetch: (ref) => this.taskFormPort.fetch(this.#taskFormRequest(ref)),
				idle: (ref, key) => ({
					key,
					address: ref.address,
					seed: ref.seed,
					status: 'idle',
					bundle: null,
					error: null,
					draftGeneration: 0
				}),
				loading: (ref, key, current) => ({
					key,
					address: ref.address,
					seed: ref.seed,
					status: 'loading',
					bundle: null,
					error: null,
					draftGeneration: current?.draftGeneration ?? 0
				}),
				ready: (ref, key, bundle, current) => {
					const bump = this.#bumpDraftOnReady.has(key);
					if (bump) this.#bumpDraftOnReady.delete(key);
					const entry: TimelineFormEntry = {
						key,
						address: ref.address,
						seed: ref.seed,
						status: 'ready',
						bundle,
						error: null,
						draftGeneration: bump ? current.draftGeneration + 1 : current.draftGeneration
					};
					if (bump) this.#cache.carry(entry);
					return entry;
				},
				failed: (ref, key, err, current) => {
					this.#bumpDraftOnReady.delete(key);
					return {
						key,
						address: ref.address,
						seed: ref.seed,
						status: 'error',
						bundle: null,
						error: err instanceof Error ? err.message : String(err),
						draftGeneration: current.draftGeneration
					};
				}
			},
			this.concurrency
		);
	}

	/** Reactive snapshot of cache entries (reassigned, not deeply mutated). */
	get entries(): Record<string, TimelineFormEntry> {
		return this.#cache.entries;
	}

	get(key: string): TimelineFormEntry | undefined {
		return this.#cache.get(key);
	}

	/** Abort the prior stream, clear queue; re-apply staged putReady carry. */
	beginStream(streamKey: string, opts?: TimelineFormStreamOptions): void {
		if (!this.#cache.beginStream(streamKey)) return;
		this.#preview = opts?.preview === true;
		this.#bumpDraftOnReady.clear();
		this.#pendingBundles.clear();
	}

	#taskFormRequest({ address: addr, seed }: FormCacheRef) {
		return {
			stream: addr.stream,
			instance: addr.instance || undefined,
			preview: this.#preview && !addr.instance.trim() ? true : undefined,
			jobId: addr.jobId,
			taskId: addr.taskId,
			jobInstanceId: wireJobInstanceId(addr),
			seed: Object.keys(seed).length > 0 ? seed : undefined
		};
	}

	enqueue(addrs: TaskAddress[]): void {
		this.enqueueSeeded(addrs.map((address) => formRef(address)));
	}

	/** Provisional seeded starts get their own entry and send the seed on the task-form fetch. */
	enqueueSeeded(refs: readonly FormCacheRef[]): void {
		this.#cache.enqueue(refs.map((r) => formRef(r.address, r.seed)));
	}

	/** Seed from Commit follow-through — skips network for this address. */
	putReady(addr: TaskAddress, bundle: TaskFormBundle, seed?: EmbedSeed): void {
		const ref = formRef(addr, seed);
		const key = formEntryKey(addr, ref.seed);
		this.#cache.drop(key);
		this.#pendingBundles.delete(key);
		const entry: TimelineFormEntry = {
			key,
			address: addr,
			seed: ref.seed,
			status: 'ready',
			bundle,
			error: null,
			draftGeneration: this.#cache.get(key)?.draftGeneration ?? 0
		};
		this.#cache.set(entry);
		// Carry across the next beginStream (soft-nav remount).
		this.#cache.carry(entry);
	}

	/**
	 * Remount-only: advance draftGeneration while keeping the ready bundle, or
	 * take the newest one when the form was held.
	 * Prefer TimelineSession.domainChanged with a stay submitMany — that path drops
	 * stale bindings and refetches.
	 * No-op when the address is not cached (nothing to re-bind).
	 */
	beginFreshDraft(addr: TaskAddress, seed?: EmbedSeed): void {
		const existing = this.#cache.get(formEntryKey(addr, seed));
		if (!existing) return;
		if (isHeldForm(existing)) {
			this.acceptStale(existing.key);
			return;
		}
		const entry: TimelineFormEntry = {
			...existing,
			draftGeneration: existing.draftGeneration + 1
		};
		this.#cache.set(entry);
		if (entry.status === 'ready' && entry.bundle) this.#cache.carry(entry);
	}

	/**
	 * Stay submitMany after Domain Commit: every cached form bundle in the current
	 * stream may hold stale bindings.domain. Ready entries keep paint while
	 * refetching (always-open composer must not flash a skeleton), then swap the
	 * bundle and advance draftGeneration so Form remounts on a cleared draft +
	 * fresh chrome bindings. Held entries stay as mounted. Error/loading entries
	 * hard-restart. Resolves when every fetch in the wave settles (including abort /
	 * gen-discard).
	 */
	refreshAllAfterDomainCommit(opts: { hold?: FormHold } = {}): Promise<void> {
		const pending: Promise<void>[] = [];
		for (const entry of Object.values(this.entries)) {
			if (entry.status === 'ready') {
				pending.push(this.#refreshOne(entry, { hold: opts.hold ?? (() => false), remount: true }));
			} else if (entry.status === 'error' || entry.status === 'loading') {
				this.#bumpDraftOnReady.add(entry.key);
				pending.push(this.#restartFetch(entry));
			}
		}
		return joinFetches(pending);
	}

	/**
	 * Background refetch of ready bundles; nothing drops to a skeleton. When a fetch
	 * lands with a different form, hold(entry) decides: held → keep the mounted
	 * bundle, stash the new one, mark stale; otherwise swap the bundle in and call
	 * onSwap. Resolves when every fetch in the wave settles (including abort /
	 * gen-discard).
	 */
	revalidateAll(opts: { hold: FormHold; onSwap?: (ref: FormCacheRef) => void }): Promise<void> {
		const pending: Promise<void>[] = [];
		for (const entry of Object.values(this.entries)) {
			if (entry.status === 'ready') {
				pending.push(this.#refreshOne(entry, { ...opts, remount: false }));
			} else if (entry.status === 'error' || entry.status === 'loading') {
				pending.push(this.#restartFetch(entry));
			}
		}
		return joinFetches(pending);
	}

	/** Ends a hold with the newest data: the stashed bundle, a refetch, or no form at all. */
	acceptStale(key: string): void {
		const current = this.#cache.get(key);
		if (!current || !isHeldForm(current)) return;
		if (current.unsubmittable) {
			this.invalidate(key);
			return;
		}
		const pending = this.#pendingBundles.get(key);
		if (pending) {
			this.#swap(current, pending);
			return;
		}
		this.#bumpDraftOnReady.add(key);
		void this.#restartFetch(current);
	}

	/** Drops the hold without loading anything: the form was committed, so a refresh follows. */
	clearHold(key: string): void {
		const current = this.#cache.get(key);
		if (!current || !isHeldForm(current)) return;
		this.#pendingBundles.delete(key);
		this.#cache.set({ ...current, stale: false, unsubmittable: false });
	}

	/** Whether the Task behind a held form still accepts a Commit. */
	setSubmittable(key: string, submittable: boolean): void {
		const current = this.#cache.get(key);
		if (current?.status !== 'ready' || !current.unsubmittable === submittable) return;
		this.#cache.set({ ...current, unsubmittable: !submittable });
	}

	invalidate(key: string): void {
		this.#bumpDraftOnReady.delete(key);
		this.#pendingBundles.delete(key);
		this.#cache.invalidate(key);
	}

	dispose(): void {
		this.#cache.dispose();
		this.#preview = false;
		this.#bumpDraftOnReady.clear();
		this.#pendingBundles.clear();
	}

	/** Keeps #bumpDraftOnReady: the restarted fetch is the one that should bump. */
	#restartFetch(ref: FormCacheRef): Promise<void> {
		const next = formRef(ref.address, ref.seed);
		this.#pendingBundles.delete(formEntryKey(next.address, next.seed));
		return this.#cache.restart(next);
	}

	#swap(current: TimelineFormEntry, bundle: TaskFormBundle): void {
		this.#pendingBundles.delete(current.key);
		const entry: TimelineFormEntry = {
			...current,
			bundle,
			stale: false,
			draftGeneration: current.draftGeneration + 1
		};
		this.#cache.set(entry);
		this.#cache.recarry(entry);
	}

	/**
	 * Keeps ready paint while fetching. `remount` reopens the form even when the
	 * fresh bundle is the same one (own Commit: the mounted values are spent). A
	 * failure keeps the prior ready paint.
	 */
	#refreshOne(
		{ key, address, seed }: TimelineFormEntry,
		opts: { hold: FormHold; onSwap?: (ref: FormCacheRef) => void; remount: boolean }
	): Promise<void> {
		return this.#cache.refetch(
			key,
			() => this.taskFormPort.fetch(this.#taskFormRequest({ address, seed })),
			(result) => {
				const current = this.#cache.get(key);
				if (current?.status !== 'ready') return;
				const held = opts.hold(current);
				if (!result.ok) {
					if (held) {
						this.#pendingBundles.delete(key);
						this.#cache.set({ ...current, stale: true });
					}
					return;
				}
				const fresh = result.value;
				const unchanged = current.bundle !== null && sameTaskForm(current.bundle, fresh);
				if (unchanged && (held || !opts.remount)) {
					// Not a swap: the form reads the same, only its `$next` preview may move.
					this.#pendingBundles.delete(key);
					const entry: TimelineFormEntry = { ...current, bundle: fresh, stale: false };
					this.#cache.set(entry);
					this.#cache.recarry(entry);
					return;
				}
				if (held) {
					this.#pendingBundles.set(key, fresh);
					this.#cache.set({ ...current, stale: true });
					return;
				}
				this.#swap(current, fresh);
				opts.onSwap?.({ address, seed });
			}
		);
	}
}

export function createTimelineFormCache(options: TimelineFormCacheOptions = {}): TimelineFormCache {
	return new TimelineFormCache(options);
}

/** Process-wide timeline cache so Play→instance soft-nav keeps ready bundles. */
export const timelineFormCache = createTimelineFormCache();

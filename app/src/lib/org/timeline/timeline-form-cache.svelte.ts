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
	/** Held as mounted, and the last fetch failed: nobody knows whether newer data exists. */
	refreshFailed?: boolean;
	/** Held as mounted although the Task can no longer be submitted; see acceptStale. */
	unsubmittable?: boolean;
};

/** The mounted form is the operator's: it changes only when they accept, reset, commit or close it. */
export function isHeldForm(
	entry: Pick<TimelineFormEntry, 'stale' | 'refreshFailed' | 'unsubmittable'> | undefined
): boolean {
	return Boolean(entry?.stale || entry?.refreshFailed || entry?.unsubmittable);
}

/** Asked when a fetch lands: true keeps the mounted form as it is. */
export type FormHold = (entry: TimelineFormEntry) => boolean;

export type FormLanding = {
	hold: FormHold;
	/** The form was replaced or dropped, not merely refreshed in place. */
	onSwap?: (ref: FormCacheRef) => void;
};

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
 * Whose act it is does not belong to what was typed: without it a held form could
 * never ask the person which role they act in.
 */
function withActingRoles(
	mounted: TaskFormBundle | null,
	fresh: TaskFormBundle
): TaskFormBundle | null {
	if (!mounted || JSON.stringify(mounted.actingRoles) === JSON.stringify(fresh.actingRoles)) {
		return mounted;
	}
	return { ...mounted, actingRoles: fresh.actingRoles };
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

	/** putReady for a form that may be on screen: what is mounted follows the refresh rule. */
	offerReady(addr: TaskAddress, bundle: TaskFormBundle, landing: FormLanding): void {
		const key = formEntryKey(addr);
		const current = this.#cache.get(key);
		if (current?.status !== 'ready') {
			this.putReady(addr, bundle);
			return;
		}
		this.#cache.drop(key);
		this.#land(current, bundle, landing);
	}

	/**
	 * The operator cleared the form: reopen it on the newest bundle at hand.
	 * No-op when the address is not cached (nothing to re-bind).
	 */
	beginFreshDraft(addr: TaskAddress, seed?: EmbedSeed): void {
		const existing = this.#cache.get(formEntryKey(addr, seed));
		if (!existing) return;
		if (existing.unsubmittable) {
			this.invalidate(existing.key);
			return;
		}
		const entry: TimelineFormEntry = {
			...existing,
			bundle: this.#pendingBundles.get(existing.key) ?? existing.bundle,
			stale: false,
			draftGeneration: existing.draftGeneration + 1
		};
		this.#pendingBundles.delete(existing.key);
		this.#cache.set(entry);
		if (entry.status === 'ready' && entry.bundle) this.#cache.carry(entry);
	}

	/**
	 * Background refetch of ready bundles; nothing drops to a skeleton. When a fetch
	 * lands with a different form, hold(entry) decides: held → keep the mounted
	 * bundle, stash the new one, mark stale; otherwise swap the bundle in and call
	 * onSwap. `spent` forms were just committed, so they reopen even on an equal
	 * bundle. A form that is not `served` is not asked for and stays as it is.
	 * Resolves when every fetch in the wave settles (including abort /
	 * gen-discard).
	 */
	revalidateAll(
		opts: FormLanding & {
			spent?: readonly string[];
			served?: (entry: TimelineFormEntry) => boolean;
		}
	): Promise<void> {
		const pending: Promise<void>[] = [];
		for (const entry of Object.values(this.entries)) {
			if (opts.served && !opts.served(entry)) continue;
			const spent = opts.spent?.includes(entry.key) === true;
			if (entry.status === 'ready') {
				pending.push(this.#refreshOne(entry, { ...opts, spent }));
			} else if (entry.status === 'error' || entry.status === 'loading') {
				if (spent) this.#bumpDraftOnReady.add(entry.key);
				pending.push(this.#restartFetch(entry));
			}
		}
		return joinFetches(pending);
	}

	/**
	 * Ends a hold with the newest data. A form that takes no Commit any more goes;
	 * the stashed bundle swaps in at once. After a failed fetch the data is loaded
	 * first and the mounted form stays until it arrives, so a second failure loses
	 * nothing; `hold` is asked only then.
	 */
	async acceptStale(key: string, landing: Partial<FormLanding> = {}): Promise<void> {
		const current = this.#cache.get(key);
		if (!current || !isHeldForm(current)) return;
		const { hold = () => false, onSwap } = landing;
		if (current.unsubmittable) {
			this.invalidate(key);
			onSwap?.(current);
			return;
		}
		const pending = this.#pendingBundles.get(key);
		if (pending && !current.refreshFailed) {
			this.#swap(current, pending);
			onSwap?.(current);
			return;
		}
		await this.#refreshOne(current, { hold, onSwap });
	}

	/** Drops the hold without loading anything: for a form a refresh is about to replace. */
	clearHold(key: string): void {
		const current = this.#cache.get(key);
		if (!current || !isHeldForm(current)) return;
		this.#pendingBundles.delete(key);
		this.#cache.set({ ...current, stale: false, refreshFailed: false, unsubmittable: false });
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
			refreshFailed: false,
			unsubmittable: false,
			draftGeneration: current.draftGeneration + 1
		};
		this.#cache.set(entry);
		this.#cache.recarry(entry);
	}

	/** Keeps ready paint while fetching; a failure keeps the mounted form. */
	#refreshOne(
		{ key, address, seed }: TimelineFormEntry,
		landing: FormLanding & { spent?: boolean }
	): Promise<void> {
		return this.#cache.refetch(
			key,
			() => this.taskFormPort.fetch(this.#taskFormRequest({ address, seed })),
			(result) => {
				const current = this.#cache.get(key);
				if (current?.status !== 'ready') return;
				if (result.ok) {
					this.#land(current, result.value, landing);
				} else if (isHeldForm(current) || landing.hold(current)) {
					this.#cache.set({ ...current, refreshFailed: true });
				}
			}
		);
	}

	/** The one place that decides whether a newer bundle replaces the mounted form. */
	#land(
		current: TimelineFormEntry,
		fresh: TaskFormBundle,
		{ hold, onSwap, spent = false }: FormLanding & { spent?: boolean }
	): void {
		const { key, address, seed } = current;
		const same = current.bundle !== null && sameTaskForm(current.bundle, fresh);
		if (same && !spent) {
			// Not a swap: the form reads the same, only its `$next` preview may move.
			this.#pendingBundles.delete(key);
			const entry: TimelineFormEntry = {
				...current,
				bundle: fresh,
				stale: false,
				refreshFailed: false
			};
			this.#cache.set(entry);
			this.#cache.recarry(entry);
			return;
		}
		if (hold(current)) {
			this.#pendingBundles.set(key, fresh);
			const held: TimelineFormEntry = {
				...current,
				bundle: withActingRoles(current.bundle, fresh),
				stale: true,
				refreshFailed: false
			};
			this.#cache.set(held);
			if (held.bundle !== current.bundle) this.#cache.recarry(held);
			return;
		}
		this.#swap(current, fresh);
		onSwap?.({ address, seed });
	}
}

export function createTimelineFormCache(options: TimelineFormCacheOptions = {}): TimelineFormCache {
	return new TimelineFormCache(options);
}

/** Process-wide timeline cache so Play→instance soft-nav keeps ready bundles. */
export const timelineFormCache = createTimelineFormCache();

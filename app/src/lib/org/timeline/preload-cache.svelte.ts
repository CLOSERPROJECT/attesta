import { SvelteMap, SvelteSet } from 'svelte/reactivity';

import type { TaskAddress } from '../task-address.js';
import { FetchWaiters } from './fetch-waiters.js';

/**
 * Keyed preload machinery shared by the timeline form and Recap caches.
 * Hides the bounded fetch queue, the stream generation and per-key aborts that
 * keep a late response out of a newer stream or over a newer request, the waiters
 * that let a refresh wave join queued fetches, and the carry list that survives
 * exactly one stream change (Play→instance soft-nav). What a request carries
 * beyond its address, how it keys, what an entry holds and what a response means
 * stay with the policy that owns the cache.
 */

export type PreloadStatus = 'idle' | 'loading' | 'ready' | 'error';

export type PreloadPolicy<E, V, R> = {
	key(ref: R): string;
	fetch(ref: R): Promise<V>;
	idle(ref: R, key: string): E;
	loading(ref: R, key: string, current: E | undefined): E;
	/** `current` falls back to the loading entry if the key was removed mid-flight. */
	ready(ref: R, key: string, value: V, current: E): E;
	failed(ref: R, key: string, error: unknown, current: E): E;
};

export type Refetched<R> = { ok: true; value: R } | { ok: false; error: unknown };

export class PreloadCache<E extends { key: string; status: PreloadStatus }, V, R = TaskAddress> {
	readonly #policy: PreloadPolicy<E, V, R>;
	readonly #concurrency: number;

	#entries = $state.raw<Record<string, E>>({});
	#streamKey = '';
	#queue: R[] = [];
	#queued = new SvelteSet<string>();
	#inflight = 0;
	#gen = 0;
	#controllers = new SvelteMap<string, AbortController>();
	#carried: E[] = [];
	#waiters = new FetchWaiters();

	constructor(policy: PreloadPolicy<E, V, R>, concurrency: number) {
		this.#policy = policy;
		this.#concurrency = concurrency;
	}

	/** Reassigned on every change, never mutated in place. */
	get entries(): Record<string, E> {
		return this.#entries;
	}

	get(key: string): E | undefined {
		return this.#entries[key];
	}

	set(entry: E): void {
		this.#entries = { ...this.#entries, [entry.key]: entry };
	}

	/** False when already on this stream. Otherwise aborts everything and keeps only carried entries. */
	beginStream(streamKey: string): boolean {
		if (this.#streamKey === streamKey) return false;
		this.#abortAll();
		this.#streamKey = streamKey;
		this.#queue = [];
		this.#queued.clear();
		const carried = this.#carried;
		this.#carried = [];
		const next: Record<string, E> = {};
		for (const entry of carried) {
			next[entry.key] = entry;
		}
		this.#entries = next;
		return true;
	}

	/** Skips keys already queued or holding a ready/loading/error entry; errors retry only after invalidate. */
	enqueue(refs: readonly R[]): void {
		for (const ref of refs) {
			const key = this.#policy.key(ref);
			const existing = this.#entries[key];
			if (
				existing?.status === 'ready' ||
				existing?.status === 'loading' ||
				existing?.status === 'error'
			) {
				continue;
			}
			if (this.#queued.has(key)) continue;
			this.#queued.add(key);
			this.#queue.push(ref);
			this.set(this.#policy.idle(ref, key));
		}
		this.#pump();
	}

	/**
	 * Skeleton refetch through the queue so refresh waves stay within concurrency.
	 * Callers already waiting on this key join the new fetch.
	 */
	restart(ref: R): Promise<void> {
		const key = this.#policy.key(ref);
		this.abort(key);
		this.#dequeue(key);
		this.uncarry(key);
		this.set(this.#policy.loading(ref, key, this.#entries[key]));
		this.#queued.add(key);
		this.#queue.push(ref);
		const done = this.#waiters.wait(key);
		this.#pump();
		return done;
	}

	/**
	 * Background fetch outside the queue that keeps the entry painted. `land` runs
	 * in the same tick the response arrives, and not at all once a newer request
	 * for the key or a stream change superseded it.
	 */
	async refetch<R>(
		key: string,
		run: () => Promise<R>,
		land: (result: Refetched<R>) => void
	): Promise<void> {
		const gen = this.#gen;
		this.#controllers.get(key)?.abort();
		const ac = new AbortController();
		this.#controllers.set(key, ac);
		try {
			const value = await run();
			if (gen !== this.#gen || ac.signal.aborted) return;
			land({ ok: true, value });
		} catch (error) {
			if (gen !== this.#gen || ac.signal.aborted) return;
			land({ ok: false, error });
		} finally {
			if (this.#controllers.get(key) === ac) this.#controllers.delete(key);
		}
	}

	abort(key: string): void {
		this.#controllers.get(key)?.abort();
		this.#controllers.delete(key);
	}

	/** Cancels any fetch for the key and releases its waiters; the entry stays. */
	drop(key: string): void {
		this.abort(key);
		this.#dequeue(key);
		this.#waiters.settle(key);
	}

	invalidate(key: string): void {
		this.drop(key);
		const next = { ...this.#entries };
		delete next[key];
		this.#entries = next;
	}

	/** Restores the entry on the next stream change (once). */
	carry(entry: E): void {
		this.#carried = this.#carried.filter((e) => e.key !== entry.key);
		this.#carried.push(entry);
	}

	uncarry(key: string): void {
		this.#carried = this.#carried.filter((e) => e.key !== key);
	}

	/** Keeps a carried entry in step with a newer one; no-op when not carried. */
	recarry(entry: E): void {
		if (this.#carried.some((e) => e.key === entry.key)) {
			this.#carried = this.#carried.map((e) => (e.key === entry.key ? entry : e));
		}
	}

	dispose(): void {
		this.#abortAll();
		this.#streamKey = '';
		this.#queue = [];
		this.#queued.clear();
		this.#entries = {};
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

	#dequeue(key: string): void {
		this.#queued.delete(key);
		this.#queue = this.#queue.filter((r) => this.#policy.key(r) !== key);
	}

	#pump(): void {
		while (this.#inflight < this.#concurrency && this.#queue.length > 0) {
			const ref = this.#queue.shift();
			if (!ref) break;
			const key = this.#policy.key(ref);
			this.#queued.delete(key);
			if (this.#entries[key]?.status === 'ready') continue;
			void this.#fetchOne(ref, key);
		}
	}

	async #fetchOne(ref: R, key: string): Promise<void> {
		const gen = this.#gen;
		const waiters = this.#waiters.take(key);
		const ac = new AbortController();
		this.#controllers.set(key, ac);
		this.#inflight += 1;
		const loading = this.#policy.loading(ref, key, this.#entries[key]);
		this.set(loading);

		try {
			const value = await this.#policy.fetch(ref);
			if (gen !== this.#gen || ac.signal.aborted) return;
			this.set(this.#policy.ready(ref, key, value, this.#entries[key] ?? loading));
		} catch (err) {
			if (gen !== this.#gen || ac.signal.aborted) return;
			this.set(this.#policy.failed(ref, key, err, this.#entries[key] ?? loading));
		} finally {
			if (this.#controllers.get(key) === ac) this.#controllers.delete(key);
			this.#inflight = Math.max(0, this.#inflight - 1);
			for (const resolve of waiters) resolve();
			if (gen === this.#gen) this.#pump();
		}
	}
}

/**
 * Per-key Promise joiners for queued skeleton fetches. Callers wait on a key;
 * the fetch that starts for that key takes the list, or settle/settleAll when
 * the key is aborted / seeded without a fetch.
 */
export class FetchWaiters {
	#waiters = new Map<string, Array<() => void>>();

	wait(key: string): Promise<void> {
		return new Promise((resolve) => {
			const list = this.#waiters.get(key);
			if (list) list.push(resolve);
			else this.#waiters.set(key, [resolve]);
		});
	}

	take(key: string): Array<() => void> {
		const list = this.#waiters.get(key) ?? [];
		this.#waiters.delete(key);
		return list;
	}

	settle(key: string): void {
		for (const resolve of this.take(key)) resolve();
	}

	settleAll(): void {
		for (const key of [...this.#waiters.keys()]) {
			this.settle(key);
		}
	}
}

/** Resolve when every promise in a Domain-change fetch wave settles. */
export function joinFetches(pending: Promise<void>[]): Promise<void> {
	return Promise.all(pending).then(() => undefined);
}

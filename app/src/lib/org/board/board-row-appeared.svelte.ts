import { absorbAppearedKeys } from './appeared-keys.js';

/**
 * Tracks timeline nest-row ids across SSE reloads so only brand-new rows flash.
 * Owned by one BoardTimelineModel; reset when stream/instance scope changes.
 */
export class BoardRowAppeared {
	#seen: Set<string> | null = null;
	#active = $state.raw<ReadonlySet<string>>(new Set());

	noticeIds(ids: Iterable<string>): void {
		const { seen, appeared } = absorbAppearedKeys(this.#seen, ids);
		this.#seen = seen;
		if (appeared.length === 0) return;
		const next = new Set(this.#active);
		for (const id of appeared) next.add(id);
		this.#active = next;
	}

	reset(): void {
		this.#seen = null;
		if (this.#active.size > 0) this.#active = new Set();
	}

	has(id: string): boolean {
		return this.#active.has(id);
	}

	clear(id: string): void {
		if (!this.#active.has(id)) return;
		const next = new Set(this.#active);
		next.delete(id);
		this.#active = next;
	}
}

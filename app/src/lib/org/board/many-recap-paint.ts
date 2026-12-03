import type { BoardRecapEntryStatus } from './board-recap-cache.svelte.js';

/** Done-band / many-recap paint decision (not land / empty-compose). */
export type ManyRecapPaint = 'forced-empty' | 'loading-table' | 'error' | 'ready-table';

export type ManyRecapPaintEntry = {
	status: BoardRecapEntryStatus;
	rowCount: number;
};

/**
 * Select many-recap chrome from the empty prop + cache snapshot.
 * When empty=false (Done-band after Commit), zero rows — including ready-empty
 * from timeline preload — paint loading-table, never Inbox empty.
 */
export function manyRecapPaint(
	empty: boolean,
	entry: ManyRecapPaintEntry | null | undefined
): ManyRecapPaint {
	if (empty) return 'forced-empty';
	if (!entry || entry.status === 'idle' || entry.status === 'loading') {
		return 'loading-table';
	}
	if (entry.status === 'error') return 'error';
	if (entry.rowCount === 0) return 'loading-table';
	return 'ready-table';
}

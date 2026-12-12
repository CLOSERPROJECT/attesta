import type { TimelineRecapEntryStatus } from './timeline-recap-cache.svelte.js';

/** Done-band / many-recap paint decision (not land / empty-compose). */
export type ManyRecapPaint = 'forced-empty' | 'loading-table' | 'error' | 'ready-table';

export type ManyRecapPaintEntry = {
	status: TimelineRecapEntryStatus;
	rowCount: number;
};

/**
 * Select many-recap chrome from the empty prop + cache snapshot.
 * When empty=false (Done-band after Commit), ready with zero rows paints the
 * table empty-state row — never Inbox forced-empty. Loading stays a wrapper concern.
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
	return 'ready-table';
}

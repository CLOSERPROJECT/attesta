import type { TimelineView } from '../timeline/types.js';

/** All nest-row ids in the timeline DTO (not filter-visible only). */
export function timelineRowIds(view: TimelineView | null | undefined): string[] {
	if (!view?.steps?.length) return [];
	const ids: string[] = [];
	for (const step of view.steps) {
		for (const row of step.rows ?? []) {
			ids.push(row.id);
		}
	}
	return ids;
}

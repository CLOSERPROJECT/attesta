import { createContext } from 'svelte';

/**
 * Timeline-scoped collapse-all signal for substep detail Collapsibles only.
 * Bump epoch; substeps set detailsOpen=false when epoch changes from 0.
 * Step/row open state comes from timeline DTO Expanded (act-now nests). Embeds use TimelineEmbedOpen.closeAll.
 */
export class TimelineNestCollapse {
	epoch = $state(0);

	collapseAll(): void {
		this.epoch += 1;
	}
}

export const [getTimelineNestCollapse, setTimelineNestCollapse] =
	createContext<TimelineNestCollapse>();

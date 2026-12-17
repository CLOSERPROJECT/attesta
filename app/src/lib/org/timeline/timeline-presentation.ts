import type { TimelineRoleBadge } from './types.js';
import { nestStatusChipVisible } from './stream-status-label.js';
import {
	nestOpenForShowAll,
	nestOpenOnPaint,
	type NestOpenPaintInput
} from './timeline-nest-open.js';
import { timelineRoleBadgesVisible } from './timeline-role-badge-label.js';

export { nestOpenOnPaint, type NestOpenPaintInput };

/** Timeline projection and presentation from stream status and the Show-all toggle. */
export type TimelinePresentation = {
	projectAll: boolean;
	showAllFilterVisible: boolean;
	nestStatusChips: boolean;
	instanceStatusChip: boolean;
	/** Done/archive: show Passports aside when data exists. Active: hide until user reveals. */
	passportsAsideAutoVisible: boolean;
	/** Active only: DPP control next to Show-all that reveals the Passports aside. */
	dppRevealButtonVisible: boolean;
	/** Done archive: closed cards do not fade. */
	archive: boolean;
};

/** Status-owned chrome: independent of the Show-all toggle. */
export type TimelineStatusChrome = Pick<
	TimelinePresentation,
	| 'showAllFilterVisible'
	| 'nestStatusChips'
	| 'instanceStatusChip'
	| 'passportsAsideAutoVisible'
	| 'dppRevealButtonVisible'
	| 'archive'
>;

/**
 * Toggle-owned projection: forMyRole filter vs show-all (role chips follow projectAll).
 * Nest Collapsible open under Show-all is a trail outcome (`nestOpenForToggle`), not a bag field.
 */
export type TimelineToggleEffects = Pick<TimelinePresentation, 'projectAll'>;

const activeChrome: TimelineStatusChrome = {
	showAllFilterVisible: true,
	nestStatusChips: true,
	instanceStatusChip: false,
	passportsAsideAutoVisible: false,
	dppRevealButtonVisible: true,
	archive: false
};

const doneChrome: TimelineStatusChrome = {
	showAllFilterVisible: true,
	nestStatusChips: false,
	instanceStatusChip: true,
	passportsAsideAutoVisible: true,
	dppRevealButtonVisible: false,
	archive: true
};

/** Archive vs active toolbar/nest chrome from stream status. */
export function statusChrome(status: string | undefined | null): TimelineStatusChrome {
	return status === 'done' ? doneChrome : activeChrome;
}

/** Projection from the Show-all toggle. */
export function toggleEffects(showAllToggle: boolean): TimelineToggleEffects {
	return { projectAll: showAllToggle };
}

/** Compose status chrome with toggle effects. */
export function timelinePresentation(
	status: string | undefined | null,
	showAllToggle: boolean
): TimelinePresentation {
	return { ...statusChrome(status), ...toggleEffects(showAllToggle) };
}

/** Product default for Show-all when a view first loads in a scope (model seeds once). */
export function defaultShowAllForStatus(status: string | undefined | null): boolean {
	return status === 'done';
}

/** Trail outcome: role pills for a substep under current presentation. */
export function visibleRoleBadges(
	presentation: TimelinePresentation,
	badges: TimelineRoleBadge[] | undefined
): TimelineRoleBadge[] {
	return timelineRoleBadgesVisible(presentation.projectAll, badges);
}

/** Trail outcome: whether a nest status chip shows under current presentation. */
export function nestStatusChipShown(
	presentation: TimelinePresentation,
	status: string | undefined | null
): boolean {
	return nestStatusChipVisible(status, { nestStatusChips: presentation.nestStatusChips });
}

/**
 * Trail outcome: nest Collapsible open under Show-all.
 * ON → force open; OFF → sticky (leave current). Policy lives in timeline-nest-open.
 */
export function nestOpenForToggle(
	current: boolean,
	presentation: Pick<TimelinePresentation, 'projectAll'>
): boolean {
	return nestOpenForShowAll(current, presentation.projectAll);
}

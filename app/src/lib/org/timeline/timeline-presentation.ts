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

/** An archive too, but the nests still have to tell what was done from what was not. */
const endedChrome: TimelineStatusChrome = { ...doneChrome, nestStatusChips: true };

/** Archive vs active toolbar/nest chrome from stream status. */
export function statusChrome(status: string | undefined | null): TimelineStatusChrome {
	if (status === 'ended') return endedChrome;
	return status === 'done' ? doneChrome : activeChrome;
}

/** Compose status chrome with Show-all projection (`projectAll`). Nest Collapsible open under Show-all is nest-open policy (`nestOpenForShowAll`), not a bag field. */
export function timelinePresentation(
	status: string | undefined | null,
	showAllToggle: boolean
): TimelinePresentation {
	return { ...statusChrome(status), projectAll: showAllToggle };
}

/** Product default for Show-all when a view first loads in a scope (model seeds once). */
export function defaultShowAllForStatus(status: string | undefined | null): boolean {
	return status === 'done' || status === 'ended';
}

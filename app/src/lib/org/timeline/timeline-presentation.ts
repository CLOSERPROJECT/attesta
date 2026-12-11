/** Timeline projection and presentation from stream status and the Show-all toggle. */
export type TimelinePresentation = {
	projectAll: boolean;
	showAllFilterVisible: boolean;
	nestStatusChips: boolean;
	roleBadges: boolean;
	instanceStatusChip: boolean;
	/** Done/archive: show Passports aside when data exists. Active: hide until user reveals. */
	passportsAsideAutoVisible: boolean;
	/** Active only: DPP control next to Show-all that reveals the Passports aside. */
	dppRevealButtonVisible: boolean;
};

const activeActionable: TimelinePresentation = {
	projectAll: false,
	showAllFilterVisible: true,
	nestStatusChips: true,
	roleBadges: false,
	instanceStatusChip: false,
	passportsAsideAutoVisible: false,
	dppRevealButtonVisible: true
};

const activeShowAll: TimelinePresentation = {
	projectAll: true,
	showAllFilterVisible: true,
	nestStatusChips: true,
	roleBadges: true,
	instanceStatusChip: false,
	passportsAsideAutoVisible: false,
	dppRevealButtonVisible: true
};

const doneArchive: TimelinePresentation = {
	projectAll: true,
	showAllFilterVisible: false,
	nestStatusChips: false,
	roleBadges: false,
	instanceStatusChip: true,
	passportsAsideAutoVisible: true,
	dppRevealButtonVisible: false
};

/** Done = archive presentation; otherwise toggle picks forMyRole filter vs show-all. */
export function timelinePresentation(
	status: string | undefined | null,
	showAllToggle: boolean
): TimelinePresentation {
	if (status === 'done') return doneArchive;
	return showAllToggle ? activeShowAll : activeActionable;
}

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
	/** Done archive: closed cards do not fade. */
	archive: boolean;
};

const activeActionable: TimelinePresentation = {
	projectAll: false,
	showAllFilterVisible: true,
	nestStatusChips: true,
	roleBadges: false,
	instanceStatusChip: false,
	passportsAsideAutoVisible: false,
	dppRevealButtonVisible: true,
	archive: false
};

const activeShowAll: TimelinePresentation = {
	projectAll: true,
	showAllFilterVisible: true,
	nestStatusChips: true,
	roleBadges: true,
	instanceStatusChip: false,
	passportsAsideAutoVisible: false,
	dppRevealButtonVisible: true,
	archive: false
};

/** Done archive chrome shared by both Show-all states. */
const doneChrome = {
	showAllFilterVisible: true,
	nestStatusChips: false,
	instanceStatusChip: true,
	passportsAsideAutoVisible: true,
	dppRevealButtonVisible: false,
	archive: true
} as const;

const doneShowAll: TimelinePresentation = {
	...doneChrome,
	projectAll: true,
	roleBadges: true
};

const doneActionable: TimelinePresentation = {
	...doneChrome,
	projectAll: false,
	roleBadges: false
};

/** Toggle picks forMyRole vs show-all; done keeps archive chrome and defaults Show-all on in the model. */
export function timelinePresentation(
	status: string | undefined | null,
	showAllToggle: boolean
): TimelinePresentation {
	if (status === 'done') return showAllToggle ? doneShowAll : doneActionable;
	return showAllToggle ? activeShowAll : activeActionable;
}

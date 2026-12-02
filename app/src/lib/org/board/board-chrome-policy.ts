/** Board projection + presentation chrome from stream status and the Show-all toggle. */
export type BoardChromePolicy = {
	projectAll: boolean;
	showAllFilterVisible: boolean;
	nestStatusChips: boolean;
	roleBadges: boolean;
	lockedFade: boolean;
	instanceStatusChip: boolean;
	/** Done/archive: show Passports aside when data exists. Active: hide until user reveals. */
	passportsAsideAutoVisible: boolean;
	/** Active only: DPP control next to Show-all that reveals the Passports aside. */
	dppRevealButtonVisible: boolean;
};

const activeActionable: BoardChromePolicy = {
	projectAll: false,
	showAllFilterVisible: true,
	nestStatusChips: true,
	roleBadges: false,
	lockedFade: true,
	instanceStatusChip: false,
	passportsAsideAutoVisible: false,
	dppRevealButtonVisible: true
};

const activeShowAll: BoardChromePolicy = {
	projectAll: true,
	showAllFilterVisible: true,
	nestStatusChips: true,
	roleBadges: true,
	lockedFade: true,
	instanceStatusChip: false,
	passportsAsideAutoVisible: false,
	dppRevealButtonVisible: true
};

const doneArchive: BoardChromePolicy = {
	projectAll: true,
	showAllFilterVisible: false,
	nestStatusChips: false,
	roleBadges: false,
	lockedFade: false,
	instanceStatusChip: true,
	passportsAsideAutoVisible: true,
	dppRevealButtonVisible: false
};

/** Done = archive chrome; otherwise toggle picks forMyRole filter vs show-all. */
export function boardChromePolicy(
	status: string | undefined | null,
	showAllToggle: boolean
): BoardChromePolicy {
	if (status === 'done') return doneArchive;
	return showAllToggle ? activeShowAll : activeActionable;
}

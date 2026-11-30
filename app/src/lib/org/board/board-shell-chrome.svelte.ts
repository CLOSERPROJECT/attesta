/**
 * Process-wide board chrome published into layout `org-nav`.
 * Org board mounts activate; unmount clears so non-board routes keep brand/task chrome.
 */
export type BoardShellChromeSnapshot = {
	streamTitle: string;
	instanceLabel: string;
	dashboardHref: string;
	showAllFilterVisible: boolean;
	showAll: boolean;
	setShowAll: (next: boolean) => void;
	dppRevealButtonVisible: boolean;
	passportsAsideVisible: boolean;
	togglePassportsAside: () => void;
	passportCount: number;
	instanceStatusChip: boolean;
};

class BoardShellChrome {
	active = $state(false);
	streamTitle = $state('');
	instanceLabel = $state('');
	dashboardHref = $state('');
	showAllFilterVisible = $state(false);
	showAll = $state(false);
	dppRevealButtonVisible = $state(false);
	passportsAsideVisible = $state(false);
	passportCount = $state(0);
	instanceStatusChip = $state(false);

	#setShowAll: (next: boolean) => void = () => {};
	#togglePassportsAside: () => void = () => {};

	publish = (snapshot: BoardShellChromeSnapshot): void => {
		this.active = true;
		this.streamTitle = snapshot.streamTitle;
		this.instanceLabel = snapshot.instanceLabel;
		this.dashboardHref = snapshot.dashboardHref;
		this.showAllFilterVisible = snapshot.showAllFilterVisible;
		this.showAll = snapshot.showAll;
		this.#setShowAll = snapshot.setShowAll;
		this.dppRevealButtonVisible = snapshot.dppRevealButtonVisible;
		this.passportsAsideVisible = snapshot.passportsAsideVisible;
		this.#togglePassportsAside = snapshot.togglePassportsAside;
		this.passportCount = snapshot.passportCount;
		this.instanceStatusChip = snapshot.instanceStatusChip;
	};

	setShowAll = (next: boolean): void => {
		this.showAll = next;
		this.#setShowAll(next);
	};

	togglePassportsAside = (): void => {
		this.#togglePassportsAside();
	};

	clear = (): void => {
		this.deactivate();
	};

	deactivate = (): void => {
		this.active = false;
		this.streamTitle = '';
		this.instanceLabel = '';
		this.dashboardHref = '';
		this.showAllFilterVisible = false;
		this.showAll = false;
		this.#setShowAll = () => {};
		this.dppRevealButtonVisible = false;
		this.passportsAsideVisible = false;
		this.#togglePassportsAside = () => {};
		this.passportCount = 0;
		this.instanceStatusChip = false;
	};
}

export const boardShellChrome = new BoardShellChrome();

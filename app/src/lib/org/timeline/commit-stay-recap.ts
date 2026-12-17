/** Post-stay confirmation surface (ADR-0006 stay; no under-form Continue / HttpLinkStrip). */
export type StayConfirmSurface = 'once-recap' | 'many-recap';

/** Stay Commit → confirmation surface + Form freshness policy. */
export type StayAftermath = {
	confirmSurface: StayConfirmSurface;
	/**
	 * When true, Domain may have changed: soft-refetch form bundles for the
	 * timeline scope (keep ready paint; no skeleton flash) and remount Form on a
	 * cleared draft when the fresh bundle lands
	 * (TimelineSession.domainChanged: follow 'stay' with submitMany).
	 * Pre-submit composer open/close does not run this path. Once stay does not
	 * refresh (Form stays behind once-recap).
	 * Stay still reloads the timeline and hydrates the Worklist via domainChanged.
	 */
	refreshForms: boolean;
	/**
	 * Drop session under-form leave links. Stay confirmation owns links on the
	 * once/many recap tables; keeping session links would bleed into any other
	 * open TaskForm (e.g. lot_processing/startLot after intake/register).
	 */
	clearUnderFormLinks: boolean;
};

/** Stay Commit → which embed confirmation to land on. */
export function stayConfirmSurface(submitMany: boolean): StayConfirmSurface {
	return submitMany ? 'many-recap' : 'once-recap';
}

/** Stay Commit → confirmation + Form freshness after Domain Commit. */
export function stayAftermath(submitMany: boolean): StayAftermath {
	return {
		confirmSurface: stayConfirmSurface(submitMany),
		refreshForms: submitMany,
		clearUnderFormLinks: true
	};
}

/** Submit-many embed layout flags (always-open composer; no "+ New" land). */
export type ManyChrome = {
	composerVisible: boolean;
	doneBandVisible: boolean;
	/** Done-band muted shell while the live form is up (table stays open). */
	formActive: boolean;
};

/**
 * Submit-many embed chrome: live Commit form while orgActionable (todo);
 * Recap band when ≥1 Submission on a mounted Job. Provisional / empty
 * jobInstanceId never shows the band. No "+ New" gate — form stays open on Commit.
 */
export function manyChrome(input: {
	submissionCount: number;
	orgActionable: boolean;
	provisionalJob: boolean;
	jobInstanceId: string;
}): ManyChrome {
	const composerVisible = input.orgActionable;
	const doneBandVisible =
		input.submissionCount > 0 && !input.provisionalJob && Boolean(input.jobInstanceId);
	return {
		composerVisible,
		doneBandVisible,
		formActive: composerVisible
	};
}

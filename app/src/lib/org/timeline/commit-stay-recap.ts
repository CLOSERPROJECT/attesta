/** Post-stay confirmation surface (ADR-0006 stay; no under-form Continue / HttpLinkStrip). */
export type StayConfirmSurface = 'once-recap' | 'many-recap';

/** Stay Commit → confirmation surface + link policy; form freshness is planTimelineRefresh. */
export type StayAftermath = {
	confirmSurface: StayConfirmSurface;
	/**
	 * Drop session under-form leave links. Stay confirmation owns links on the
	 * once/many recap tables; keeping session links would bleed into any other
	 * open TaskForm (e.g. lot_processing/weigh after intake/register).
	 */
	clearUnderFormLinks: boolean;
};

/** Stay Commit → which embed confirmation to land on. */
export function stayConfirmSurface(submitMany: boolean): StayConfirmSurface {
	return submitMany ? 'many-recap' : 'once-recap';
}

export function stayAftermath(submitMany: boolean): StayAftermath {
	return {
		confirmSurface: stayConfirmSurface(submitMany),
		clearUnderFormLinks: true
	};
}

/** Submit-many embed layout flags (always-open composer; no "+ New" land). */
export type ManyChrome = {
	composerVisible: boolean;
	doneBandVisible: boolean;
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
	return {
		composerVisible: input.orgActionable,
		doneBandVisible:
			input.submissionCount > 0 && !input.provisionalJob && Boolean(input.jobInstanceId)
	};
}

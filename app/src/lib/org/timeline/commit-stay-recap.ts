/** Post-stay confirmation surface (ADR-0006 stay; no under-form Continue / HttpLinkStrip). */
export type StayConfirmSurface = 'once-recap' | 'many-recap';

/** Stay Commit → confirmation surface + Form freshness policy. */
export type StayAftermath = {
	confirmSurface: StayConfirmSurface;
	/**
	 * When true, Domain may have changed: refetch form bundles for the timeline
	 * scope and remount Form on a cleared draft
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

/**
 * Submit-many embed land surface (Option C).
 * Mode owns composer / Done-band visibility — remountForms, draftGeneration,
 * and confirmRecap catch-up must not infer open/closed. The one exception is
 * `submissionsAppeared`: a peer's first submission (SSE refresh) may move
 * `empty-compose` → `composing`; it never overrides own Commit/discard/open.
 */
export type ManyLandSurface = 'empty-compose' | 'done-band' | 'composing';

/**
 * Land chrome: surface + sticky peer-expand flag.
 * Expand stays true until local land / address re-init clears it; the band
 * Collapsible bind:open still lets the user collapse.
 */
export type ManyLandChrome = { surface: ManyLandSurface; expandDone: boolean };

export type ManyLandEvent =
	| { type: 'commitSuccess' }
	| { type: 'discard'; submissionCount: number }
	| { type: 'openComposer' }
	/** Peer Commit (SSE refresh) filled an empty embed; own Commit/discard surfaces win. */
	| { type: 'submissionsAppeared' };

/** First paint for a many embed address — not re-run on submission/recap catch-up. */
export function initialManyLandChrome(input: {
	submissionCount: number;
	confirmRecap: boolean;
}): ManyLandChrome {
	let surface: ManyLandSurface;
	if (input.confirmRecap) surface = 'done-band';
	else if (input.submissionCount === 0) surface = 'empty-compose';
	else surface = 'composing';
	return { surface, expandDone: false };
}

/**
 * Reduce land chrome. Local commit/discard/open clear expandDone.
 * `submissionsAppeared` sets expandDone only on empty-compose → composing.
 */
export function reduceManyLandChrome(
	chrome: ManyLandChrome,
	event: ManyLandEvent
): ManyLandChrome {
	const prev = chrome.surface;
	const surface = reduceManyLandSurface(prev, event);
	switch (event.type) {
		case 'commitSuccess':
		case 'discard':
		case 'openComposer':
			return { surface, expandDone: false };
		case 'submissionsAppeared':
			if (prev === 'empty-compose' && surface === 'composing') {
				return { surface, expandDone: true };
			}
			return { surface, expandDone: chrome.expandDone };
	}
}

/**
 * Timeline submissions.length → land. Dispatches submissionsAppeared when
 * count > 0; otherwise chrome is unchanged (effect-as-machine stays out of the panel).
 * Returns the same chrome reference when reduce is a no-op.
 */
export function applyPeerSubmissionCount(
	chrome: ManyLandChrome,
	submissionCount: number
): ManyLandChrome {
	if (submissionCount <= 0) return chrome;
	const next = reduceManyLandChrome(chrome, { type: 'submissionsAppeared' });
	if (next.surface === chrome.surface && next.expandDone === chrome.expandDone) return chrome;
	return next;
}

function reduceManyLandSurface(surface: ManyLandSurface, event: ManyLandEvent): ManyLandSurface {
	switch (event.type) {
		case 'commitSuccess':
			return 'done-band';
		case 'discard':
			return event.submissionCount === 0 ? 'empty-compose' : 'done-band';
		case 'openComposer':
			return 'composing';
		case 'submissionsAppeared':
			return surface === 'empty-compose' ? 'composing' : surface;
	}
}

/** Thin surface wrapper over initialManyLandChrome. */
export function initialManyLand(input: {
	submissionCount: number;
	confirmRecap: boolean;
}): ManyLandSurface {
	return initialManyLandChrome(input).surface;
}

/** Thin surface wrapper over reduceManyLandChrome (expandDone ignored). */
export function reduceManyLand(surface: ManyLandSurface, event: ManyLandEvent): ManyLandSurface {
	return reduceManyLandChrome({ surface, expandDone: false }, event).surface;
}

export function showComposer(surface: ManyLandSurface): boolean {
	return surface !== 'done-band';
}

/** Done/recap band + Add chrome (hidden only on empty-compose auto-open). */
export function showDoneBand(surface: ManyLandSurface): boolean {
	return surface !== 'empty-compose';
}

/** Projected panel chrome: surface + orgActionable (actionability is not a land event). */
export type ManyLandChromePlan = {
	composerVisible: boolean;
	doneBandVisible: boolean;
	expandDone: boolean;
	showAdd: boolean;
};

export function planManyLandChrome(input: {
	surface: ManyLandSurface;
	expandDone: boolean;
	orgActionable: boolean;
}): ManyLandChromePlan {
	const composerOpen = showComposer(input.surface);
	return {
		composerVisible: input.orgActionable && composerOpen,
		doneBandVisible: showDoneBand(input.surface),
		expandDone: input.expandDone,
		showAdd: input.orgActionable && !composerOpen
	};
}

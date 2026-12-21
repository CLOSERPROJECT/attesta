type SubstepPanelGate = {
	hasAddress: boolean;
	orgActionable: boolean;
	confirmRecap: boolean;
	justCompleted: boolean;
	submissionCount: number;
	/** Task status — `upcoming` mounts an empty disabled form preview. */
	streamStatus?: string;
	/** The operator's form stays up although the Task takes no Commit any more. */
	formHeld?: boolean;
};

/**
 * Whether the addressed substep body should mount EmbeddedTaskPanel
 * (many land / Done-band / once-recap / upcoming form preview) vs read-only blocked/empty copy.
 *
 * Does not choose which Collapsible mounts — address always uses one shell;
 * open state lives on TimelineEmbedOpen and survives readyWhen / lock flips.
 * orgActionable only gates Add / composer inside the panel.
 */
export function timelineSubstepShowsTaskPanel(opts: SubstepPanelGate): boolean {
	if (!opts.hasAddress) return false;
	if (opts.orgActionable || opts.formHeld) return true;
	if (opts.confirmRecap || opts.justCompleted) return true;
	if (opts.submissionCount > 0) return true;
	return opts.streamStatus === 'upcoming';
}

/**
 * Upcoming + address with no stay/history chrome: show empty disabled TaskForm
 * instead of once-recap-only / Done-band-only / blocked copy.
 */
export function timelineSubstepPreviewLocked(opts: SubstepPanelGate): boolean {
	if (!opts.hasAddress) return false;
	if (opts.streamStatus !== 'upcoming') return false;
	if (opts.orgActionable || opts.formHeld) return false;
	if (opts.confirmRecap || opts.justCompleted) return false;
	return opts.submissionCount === 0;
}

/**
 * Whether a blocked Task mounts its panel yet. The reason is the content; the
 * read-only form joins it once loaded, so neither loading nor a refused preview
 * (a provisional Start nobody may open) takes its place.
 */
export function blockedPanelMounted(opts: {
	previewLocked: boolean;
	blockedReason: string | undefined;
	formStatus: string | undefined;
}): boolean {
	return !opts.previewLocked || !opts.blockedReason || opts.formStatus === 'ready';
}

type EmbedPanelGate = SubstepPanelGate & {
	/** From `BootPreviewPresentation.forceLeafLocked` (adapter). */
	forceLeafLocked: boolean;
};

export function embedForcePreviewLocked(opts: EmbedPanelGate): boolean {
	return opts.forceLeafLocked ? opts.hasAddress : timelineSubstepPreviewLocked(opts);
}

export function embedShowsTaskPanel(opts: EmbedPanelGate): boolean {
	return opts.forceLeafLocked ? opts.hasAddress : timelineSubstepShowsTaskPanel(opts);
}

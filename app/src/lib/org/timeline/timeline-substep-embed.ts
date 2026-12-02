/**
 * Whether the addressed substep body should mount EmbeddedTaskPanel
 * (many land / Done-band / once-recap / locked form preview) vs read-only blocked/empty copy.
 *
 * Does not choose which Collapsible mounts — address always uses one shell;
 * open state lives on BoardEmbedOpen and survives readyWhen / lock flips.
 * orgActionable only gates Add / composer inside the panel.
 */
export function timelineSubstepShowsTaskPanel(opts: {
	hasAddress: boolean;
	orgActionable: boolean;
	confirmRecap: boolean;
	justCompleted: boolean;
	submissionCount: number;
	/** Stream status — `locked` mounts an empty disabled form preview. */
	streamStatus?: string;
}): boolean {
	if (!opts.hasAddress) return false;
	if (opts.orgActionable) return true;
	if (opts.confirmRecap || opts.justCompleted) return true;
	if (opts.submissionCount > 0) return true;
	return opts.streamStatus === 'locked';
}

/**
 * Next / locked + address with no stay/history chrome: show empty disabled TaskForm
 * instead of once-recap-only / Done-band-only / blocked copy.
 */
export function timelineSubstepPreviewLocked(opts: {
	hasAddress: boolean;
	orgActionable: boolean;
	confirmRecap: boolean;
	justCompleted: boolean;
	submissionCount: number;
	streamStatus: string;
}): boolean {
	if (!opts.hasAddress) return false;
	if (opts.streamStatus !== 'locked') return false;
	if (opts.orgActionable) return false;
	if (opts.confirmRecap || opts.justCompleted) return false;
	return opts.submissionCount === 0;
}

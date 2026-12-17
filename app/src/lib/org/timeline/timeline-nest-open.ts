/**
 * Nest Collapsible open policy (paint + Show-all + preview).
 * DTO `expanded` is act-now only (todo/active). Preview force-open arrives as
 * `nestInitiallyOpen`; forMyRole leaves under collapsed nests open on paint when
 * projected children exist. Show-all ON forces open; OFF leaves sticky (no auto-close).
 */

export type NestOpenPaintInput = {
	dtoExpanded: boolean | undefined;
	hasProjectedChildren: boolean;
	/** Preview forces true; play honors DTO `expanded`. */
	nestInitiallyOpen: (dtoExpanded: boolean | undefined) => boolean;
};

/** First paint open: preview/DTO act-now, else open when projected children exist. */
export function nestOpenOnPaint(input: NestOpenPaintInput): boolean {
	if (input.nestInitiallyOpen(input.dtoExpanded)) return true;
	return input.hasProjectedChildren;
}

/**
 * Show-all transition against current open.
 * ON → force open; OFF → leave current (sticky). No close policy.
 */
export function nestOpenForShowAll(current: boolean, projectAll: boolean): boolean {
	return projectAll ? true : current;
}

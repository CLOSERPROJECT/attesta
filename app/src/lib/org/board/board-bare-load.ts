/** Bare-instance drill/select runs once per scope — not again when the operator clears selection. */
export function shouldApplyBareLoadPolicy(opts: {
	focusFromUrl: boolean;
	hasSelection: boolean;
	suppressAutoFocus: boolean;
	scopeKey: string;
	appliedScopeKey: string | null;
}): boolean {
	if (opts.focusFromUrl || opts.hasSelection || opts.suppressAutoFocus) return false;
	return opts.appliedScopeKey !== opts.scopeKey;
}

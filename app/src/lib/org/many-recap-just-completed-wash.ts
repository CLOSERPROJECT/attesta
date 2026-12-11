/**
 * One-shot primary wash per submissionId.
 * Survives ManySubmissionsTable remount (Done collapsible open/close, paint swap).
 */
let startedForId: string | undefined;

/** Claim the wash for this highlight. False if already started for the same id. */
export function claimJustCompletedWash(submissionId: string | undefined): boolean {
	if (!submissionId) return false;
	if (startedForId === submissionId) return false;
	startedForId = submissionId;
	return true;
}

/** Test helper — allow the same id to wash again. */
export function resetJustCompletedWash(): void {
	startedForId = undefined;
}

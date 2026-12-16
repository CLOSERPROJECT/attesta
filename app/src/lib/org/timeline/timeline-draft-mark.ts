/**
 * Trail Bozza visibility. Done Tasks never show the mark even if a dirty
 * draft bag still lingers in session.
 */
export function draftMarkVisible(input: {
	status: string | undefined | null;
	hasDirtyDraft: boolean;
}): boolean {
	if (input.status === 'done') return false;
	return input.hasDirtyDraft;
}

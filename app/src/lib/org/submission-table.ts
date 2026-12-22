import { getLocale } from '#lib/paraglide/runtime.js';

/** "Name, Role"; the userId stands in for a missing name. */
export function formatSubmissionUser(item: {
	userName?: string;
	userId?: string;
	roleName?: string;
}): string {
	const name = item.userName?.trim() || item.userId?.trim() || '—';
	const role = item.roleName?.trim();
	return role ? `${name}, ${role}` : name;
}

export function formatSubmissionTimestamp(
	raw: string,
	locale: string | string[] = getLocale()
): string {
	if (!raw) return '—';
	const date = new Date(raw);
	if (Number.isNaN(date.getTime())) return raw;
	return new Intl.DateTimeFormat(locale, {
		dateStyle: 'medium',
		timeStyle: 'short'
	}).format(date);
}

/** True when this recap row is the Commit submissionId. */
export function recapRowMatchesSubmissionId(
	row: { submissionId: string },
	submissionId: string | undefined | null
): boolean {
	if (submissionId == null || submissionId === '') return false;
	return row.submissionId === submissionId;
}

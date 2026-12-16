import { getLocale } from '#lib/paraglide/runtime.js';

import type { TaskRecapRow, TaskRecapTable } from './task-recap-port.js';
import { formatFactValue } from './worklist-overview.js';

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

/** Prefer human-facing userName; fall back to userId. */
export function formatSubmissionUser(item: { userName?: string; userId?: string }): string {
	const name = item.userName?.trim();
	if (name) return name;
	const id = item.userId?.trim();
	return id || '—';
}

/** True when this recap row is the Commit submissionId. */
export function recapRowMatchesSubmissionId(
	row: { submissionId: string },
	submissionId: string | undefined | null
): boolean {
	if (submissionId == null || submissionId === '') return false;
	return row.submissionId === submissionId;
}

export type RecapTableSegment =
	| { kind: 'group'; key: string; label: string }
	| { kind: 'row'; row: TaskRecapRow };

/** Stable identity for group breaks (absent/null → empty string). */
export function recapGroupValueKey(value: unknown): string {
	if (value == null) return '';
	if (typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean') {
		return String(value);
	}
	return JSON.stringify(value);
}

/**
 * Insert group header segments when `table.groupBy` is set and the group cell changes.
 * Server already catalog-orders rows; this only paints breaks for many-mode.
 */
export function recapTableSegments(
	table: Pick<TaskRecapTable, 'rows' | 'groupBy'>
): RecapTableSegment[] {
	const groupBy = table.groupBy?.trim();
	if (!groupBy) {
		return table.rows.map((row) => ({ kind: 'row' as const, row }));
	}
	const out: RecapTableSegment[] = [];
	let lastKey: string | undefined;
	for (const row of table.rows) {
		const raw = row.cells[groupBy];
		const key = recapGroupValueKey(raw);
		if (lastKey === undefined || key !== lastKey) {
			out.push({ kind: 'group', key, label: formatFactValue(raw) });
			lastKey = key;
		}
		out.push({ kind: 'row', row });
	}
	return out;
}

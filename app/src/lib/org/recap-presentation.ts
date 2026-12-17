import { getLocale } from '#lib/paraglide/runtime.js';

import type { HttpLinkItem } from './commit-port.js';
import {
	formatSubmissionTimestamp,
	formatSubmissionUser
} from './submission-table.js';
import type { TaskRecapCol, TaskRecapRow, TaskRecapTable } from './task-recap-port.js';
import { formatFactValue } from './worklist-overview.js';

/** Resolved cell for RecapCell — format law lives here, not in layout adapters. */
export type RecapCellPresentation =
	| { mode: 'check'; show: true }
	| { mode: 'check'; show: false }
	| { mode: 'boolean'; value: boolean }
	| { mode: 'text'; text: string };

export type RecapPresentedColumn = {
	key: string;
	title: string;
};

export type RecapPresentedRow = {
	key: string;
	submissionId: string;
	timestamp: string;
	user: string;
	links: HttpLinkItem[];
	/** Parallel to `RecapViewModel.columns`. */
	cells: RecapCellPresentation[];
};

export type RecapTableSegment =
	| { kind: 'group'; key: string; label: string }
	| { kind: 'row'; row: RecapPresentedRow };

export type RecapViewModel = {
	columns: RecapPresentedColumn[];
	segments: RecapTableSegment[];
	showLinksColumn: boolean;
	/** Body columns + timestamp + user (+ links when any row has them). */
	colCount: number;
};

/** Present one wire cell using Config `format` (v1: `check` only). */
export function presentRecapCell(value: unknown, format?: 'check'): RecapCellPresentation {
	if (format === 'check') {
		return value === true ? { mode: 'check', show: true } : { mode: 'check', show: false };
	}
	if (typeof value === 'boolean') {
		return { mode: 'boolean', value };
	}
	return { mode: 'text', text: formatFactValue(value) };
}

export function presentRecapColumns(columns: TaskRecapCol[]): RecapPresentedColumn[] {
	return columns.map((col) => ({ key: col.key, title: col.title }));
}

export function presentRecapRow(
	columns: TaskRecapCol[],
	row: TaskRecapRow,
	locale: string | string[] = getLocale()
): RecapPresentedRow {
	return {
		key: row.key,
		submissionId: row.submissionId,
		timestamp: formatSubmissionTimestamp(row.timestamp, locale),
		user: formatSubmissionUser(row),
		links: row.links ?? [],
		cells: columns.map((col) => presentRecapCell(row.cells[col.key], col.format))
	};
}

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
 * Server already catalog-orders rows; presentation owns breaks only.
 * When `table.groups` is present (server-side tabs), skip in-row headers.
 */
function recapTableSegments(
	table: TaskRecapTable,
	locale: string | string[]
): RecapTableSegment[] {
	const groupBy = table.groupBy?.trim();
	const tabsActive = (table.groups?.length ?? 0) > 0;
	if (!groupBy || tabsActive) {
		return table.rows.map((row) => ({
			kind: 'row' as const,
			row: presentRecapRow(table.columns, row, locale)
		}));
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
		out.push({ kind: 'row', row: presentRecapRow(table.columns, row, locale) });
	}
	return out;
}

/** Many-mode view-model: segments + presented cells; wash stays in the layout adapter. */
export function buildRecapViewModel(
	table: TaskRecapTable,
	locale: string | string[] = getLocale()
): RecapViewModel {
	const columns = presentRecapColumns(table.columns);
	const showLinksColumn = table.rows.some((row) => (row.links?.length ?? 0) > 0);
	return {
		columns,
		segments: recapTableSegments(table, locale),
		showLinksColumn,
		colCount: columns.length + 2 + (showLinksColumn ? 1 : 0)
	};
}

/** Once-mode slice: same cell presentation law, transposed layout elsewhere. */
export function buildRecapOnceView(
	columns: TaskRecapCol[],
	row: TaskRecapRow,
	locale: string | string[] = getLocale()
): {
	columns: RecapPresentedColumn[];
	row: RecapPresentedRow;
} {
	return {
		columns: presentRecapColumns(columns),
		row: presentRecapRow(columns, row, locale)
	};
}

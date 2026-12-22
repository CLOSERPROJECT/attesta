import { getLocale } from '#lib/paraglide/runtime.js';

import type { HttpLinkItem } from './commit-port.js';
import { filesIn, holdsFile, type FileValue } from './file-value.js';
import { formatSubmissionTimestamp, formatSubmissionUser } from './submission-table.js';
import type { TaskRecapCol, TaskRecapRow, TaskRecapTable } from './task-recap-port.js';
import { formatFactValue } from './worklist-overview.js';

/** Resolved cell for RecapCell — format law lives here, not in layout adapters. */
export type RecapCellPresentation =
	| { mode: 'check'; show: true }
	| { mode: 'check'; show: false }
	| { mode: 'boolean'; value: boolean }
	| { mode: 'text'; text: string }
	| { mode: 'files'; files: FileValue[] }
	/** Objects; `name` is the property, `label` its title. */
	| {
			mode: 'records';
			records: { name: string; label: string; cell: RecapCellPresentation }[][];
	  };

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

export type RecapViewModel = {
	columns: RecapPresentedColumn[];
	rows: RecapPresentedRow[];
	showLinksColumn: boolean;
	/** Body columns + timestamp + user (+ links when any row has them). */
	colCount: number;
};

/** Present one wire cell of a column; `format` is Config's (v1: `check` only). */
export function presentRecapCell(
	value: unknown,
	{ format, titles = {}, order = [] }: Pick<TaskRecapCol, 'format' | 'titles' | 'order'> = {},
	/** Where the value is inside the column's objects, as in the keys of `titles`. */
	path = ''
): RecapCellPresentation {
	if (format === 'check') {
		return value === true ? { mode: 'check', show: true } : { mode: 'check', show: false };
	}
	if (typeof value === 'boolean') {
		return { mode: 'boolean', value };
	}
	const files = filesIn(value);
	if (files.length > 0) return { mode: 'files', files };
	const list: unknown[] = Array.isArray(value) ? value : [value];
	const entries = list.filter((entry) => !isEmptyObject(entry));
	if (entries.length === 0) return { mode: 'text', text: formatFactValue(null) };
	if (entries.every(isPlainFact)) {
		return { mode: 'text', text: entries.map(formatFactValue).join(', ') };
	}
	if (!holdsFile(value) && entries.some((entry) => isPlainFact(entry) || Array.isArray(entry))) {
		return { mode: 'text', text: formatFactValue(value) };
	}

	const rank = (partPath: string) => {
		const at = order.indexOf(partPath);
		return at < 0 ? order.length : at;
	};
	const records = entries.map((record) =>
		Object.entries(isPlainFact(record) ? { '': record } : (record as object))
			.map(([name, part]) => ({ name, part, partPath: path ? `${path}.${name}` : name }))
			.sort((a, b) => rank(a.partPath) - rank(b.partPath))
			.map(({ name, part, partPath }) => ({
				name,
				label: titles[partPath] ?? name,
				cell: presentRecapCell(part, { titles, order }, partPath)
			}))
	);
	return { mode: 'records', records };
}

function isPlainFact(value: unknown): boolean {
	return value === null || typeof value !== 'object';
}

function isEmptyObject(value: unknown): boolean {
	return !isPlainFact(value) && Object.keys(value as object).length === 0;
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
		cells: columns.map((col) => presentRecapCell(row.cells[col.key], col))
	};
}

/** Many-mode view-model: presented rows + cells; wash stays in the layout adapter. */
export function buildRecapViewModel(
	table: TaskRecapTable,
	locale: string | string[] = getLocale()
): RecapViewModel {
	const columns = presentRecapColumns(table.columns);
	const showLinksColumn = table.rows.some((row) => (row.links?.length ?? 0) > 0);
	return {
		columns,
		rows: table.rows.map((row) => presentRecapRow(table.columns, row, locale)),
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

import type { HttpLinkItem } from './commit-port.js';
import type { StreamScope } from './stream-scope.js';

/** Rows per many-recap page; the cache requests and the pager steps by this. */
export const RECAP_PAGE_SIZE = 10;

export type TaskRecapRequest = StreamScope & {
	jobId: string;
	taskId: string;
	jobInstanceId: string;
	/** Omit for the full table. */
	limit?: number;
	offset?: number;
};

export type TaskRecapCol = {
	key: string;
	title: string;
};

export type TaskRecapRow = {
	key: string;
	cells: Record<string, unknown>;
	submissionId: string;
	timestamp: string;
	userId: string;
	userName: string;
	links?: HttpLinkItem[];
};

/**
 * Server-projected overview table for one Submission address. Rows are
 * newest-first and may be one page: `total` counts every row, `offset` is the
 * index of `rows[0]` in the full table.
 */
export type TaskRecapTable = {
	mode: 'entity' | 'submission';
	columns: TaskRecapCol[];
	rows: TaskRecapRow[];
	total: number;
	offset: number;
};

export const EMPTY_TASK_RECAP_TABLE: TaskRecapTable = {
	mode: 'submission',
	columns: [],
	rows: [],
	total: 0,
	offset: 0
};

/** Rows in the full table, not just the page in `rows`. */
export function recapRowCount(table: TaskRecapTable | undefined): number {
	return table?.total ?? 0;
}

export type TaskRecapPort = {
	fetch(req: TaskRecapRequest): Promise<TaskRecapTable>;
};

export class TaskRecapError extends Error {
	readonly status: number;

	constructor(message: string, status: number) {
		super(message);
		this.name = 'TaskRecapError';
		this.status = status;
	}
}

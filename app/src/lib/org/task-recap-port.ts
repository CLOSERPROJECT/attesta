import type { HttpLinkItem } from './commit-port.js';
import type { StreamScope } from './stream-scope.js';

export type TaskRecapRequest = StreamScope & {
	jobId: string;
	taskId: string;
	jobInstanceId: string;
	/** Omit for the full table (HTTP sends no limit/offset). */
	page?: { limit: number; offset: number };
	/** groupBy raw key; omit for server default (first present group). */
	group?: string;
};

export type TaskRecapGroup = {
	key: string;
	label: string;
	/** Full group size before page filter (same semantics as table `total`). */
	count: number;
	/** Role-palette name when the groupBy key is a catalog row with a valid color. */
	palette?: string;
};

export type TaskRecapCol = {
	key: string;
	title: string;
	/** Presentation hint from Config (`check` → hide false/absent mark). */
	format?: 'check';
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
	/** Entity-mode group column key; rows are already catalog-ordered. */
	groupBy?: string;
	/** Present group tabs (catalog order ∪ extras); empty when no groupBy. */
	groups?: TaskRecapGroup[];
	/** Active groupBy raw key when `groups` is set (may be ""). */
	group?: string;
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

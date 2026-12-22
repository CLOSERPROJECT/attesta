import type { HttpLinkItem } from './commit-port.js';
import type { StreamScope } from './stream-scope.js';

export type TaskRecapRequest = StreamScope & {
	jobId: string;
	taskId: string;
	jobInstanceId: string;
	/** Row index the page starts at; the server clamps it and owns the page size. */
	offset?: number;
	/** Scope catalog raw key; omit for server default (first catalog key). */
	scope?: string;
};

export type TaskRecapScopeOption = {
	key: string;
	label: string;
	/** Entities under this key, independent of the active tab and paging. */
	count: number;
	/** Role-palette name when the catalog row has a valid color. */
	palette?: string;
};

export type TaskRecapScope = {
	/** Form field the active key fills. */
	field: string;
	active: string;
	/** Whole catalog in catalog order, zero counts included. */
	options: TaskRecapScopeOption[];
};

export type TaskRecapCol = {
	key: string;
	title: string;
	/** Presentation hint from Config (`check` → hide false/absent mark). */
	format?: 'check';
	/**
	 * Authored titles of the properties inside the column's objects, by path from the column:
	 * `panelId`, `site.plan`. Rows of a list add nothing to a path.
	 */
	titles?: Record<string, string>;
	/** Those properties as the Task form shows them, titled or not, by the same paths. */
	order?: string[];
};

export type TaskRecapRow = {
	key: string;
	cells: Record<string, unknown>;
	submissionId: string;
	timestamp: string;
	userId: string;
	userName: string;
	/** The role acted in, as the Config names it. */
	roleName?: string;
	links?: HttpLinkItem[];
};

/**
 * Server-projected overview table for one Submission address. Rows are
 * newest-first and may be one page: `total` counts every row, `offset` is the
 * index of `rows[0]` in the full table.
 */
export type TaskRecapTable = {
	mode: 'entity' | 'submission';
	/** Absent when the Task has no scope. */
	scope?: TaskRecapScope;
	columns: TaskRecapCol[];
	rows: TaskRecapRow[];
	total: number;
	offset: number;
	/** Server-owned page size; 0 when no table has landed. */
	limit: number;
};

export const EMPTY_TASK_RECAP_TABLE: TaskRecapTable = {
	mode: 'submission',
	columns: [],
	rows: [],
	total: 0,
	offset: 0,
	limit: 0
};

/**
 * A Scoped table only lands from a Recap with Submissions (a 404 lands as
 * `EMPTY_TASK_RECAP_TABLE`, no scope), so an empty active tab still counts.
 */
export function recapHasSubmissions(table: TaskRecapTable): boolean {
	return table.total > 0 || table.scope !== undefined;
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

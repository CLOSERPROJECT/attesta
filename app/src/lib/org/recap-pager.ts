import type { TaskRecapTable } from './task-recap-port.js';

export type RecapPager = {
	/** 1-based. */
	page: number;
	pageCount: number;
	prevOffset: number | null;
	nextOffset: number | null;
};

/** Pager for a paged recap; null when every row fits on one page. */
export function recapPager(
	table: Pick<TaskRecapTable, 'total' | 'offset' | 'limit'>
): RecapPager | null {
	const { total, offset, limit } = table;
	if (limit <= 0 || total <= limit) return null;
	const pageCount = Math.ceil(total / limit);
	const page = Math.floor(offset / limit) + 1;
	return {
		page,
		pageCount,
		prevOffset: page > 1 ? (page - 2) * limit : null,
		nextOffset: page < pageCount ? page * limit : null
	};
}

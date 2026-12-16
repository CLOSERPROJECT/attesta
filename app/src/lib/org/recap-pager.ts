import { RECAP_PAGE_SIZE } from './task-recap-port.js';

export type RecapPager = {
	/** 1-based. */
	page: number;
	pageCount: number;
	prevOffset: number | null;
	nextOffset: number | null;
};

/** Pager for a paged recap; null when every row fits on one page. */
export function recapPager(
	total: number,
	offset: number,
	pageSize: number = RECAP_PAGE_SIZE
): RecapPager | null {
	if (total <= pageSize) return null;
	const pageCount = Math.ceil(total / pageSize);
	const page = Math.min(pageCount, Math.floor(Math.max(0, offset) / pageSize) + 1);
	return {
		page,
		pageCount,
		prevOffset: page > 1 ? (page - 2) * pageSize : null,
		nextOffset: page < pageCount ? page * pageSize : null
	};
}

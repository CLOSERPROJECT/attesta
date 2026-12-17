import { wireJobInstanceId, type TaskAddress } from './task-address.js';
import type { TaskRecapRequest } from './task-recap-port.js';

/** SPA default rows per many-recap page; pager steps and cache requests use this. */
export const RECAP_PAGE_SIZE = 7;

export type RecapPager = {
	/** 1-based. */
	page: number;
	pageCount: number;
	prevOffset: number | null;
	nextOffset: number | null;
};

/**
 * Past-end clamp twin of Go `TaskRecapTable.Paged`: rewrite offset to the last
 * page start when it falls at or past `total`. Negative offsets become 0.
 * Server clamp remains wire truth; this keeps pager + request locality.
 */
export function clampRecapOffset(
	total: number,
	offset: number,
	pageSize: number = RECAP_PAGE_SIZE
): number {
	const o = Math.max(offset, 0);
	if (o >= total && total > 0) {
		return Math.floor((total - 1) / pageSize) * pageSize;
	}
	return o;
}

/**
 * Build a paged task-recap request. Always sets `page.limit` to `RECAP_PAGE_SIZE`.
 * When `total` is known, clamps `page.offset` like Go `Paged`; otherwise sends
 * `max(0, offset)`. Pass `group` (including "") once the active tab is known.
 */
export function recapPageRequest(
	addr: TaskAddress,
	offset: number,
	total?: number,
	group?: string
): TaskRecapRequest {
	const clamped =
		total === undefined ? Math.max(offset, 0) : clampRecapOffset(total, offset);
	return {
		stream: addr.stream,
		instance: addr.instance || undefined,
		jobId: addr.jobId,
		taskId: addr.taskId,
		jobInstanceId: wireJobInstanceId(addr),
		page: { limit: RECAP_PAGE_SIZE, offset: clamped },
		...(group !== undefined ? { group } : {})
	};
}

/** Pager for a paged recap; null when every row fits on one page. */
export function recapPager(
	total: number,
	offset: number,
	pageSize: number = RECAP_PAGE_SIZE
): RecapPager | null {
	if (total <= pageSize) return null;
	const pageCount = Math.ceil(total / pageSize);
	const page = Math.floor(clampRecapOffset(total, offset, pageSize) / pageSize) + 1;
	return {
		page,
		pageCount,
		prevOffset: page > 1 ? (page - 2) * pageSize : null,
		nextOffset: page < pageCount ? page * pageSize : null
	};
}

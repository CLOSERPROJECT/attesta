import { describe, expect, test } from 'vitest';

import { normalizeTaskAddress } from './task-address.js';
import {
	RECAP_PAGE_SIZE,
	clampRecapOffset,
	recapPageRequest,
	recapPager
} from './recap-pager.js';

describe('clampRecapOffset', () => {
	// Mirrors server/internal/org TaskRecapTable.Paged cases (limit 10, total 25).
	test('Go Paged window cases', () => {
		expect(clampRecapOffset(25, 0)).toBe(0);
		expect(clampRecapOffset(25, 10)).toBe(10);
		expect(clampRecapOffset(25, 20)).toBe(20);
		expect(clampRecapOffset(25, 40)).toBe(20);
		expect(clampRecapOffset(25, -3)).toBe(0);
	});

	test('empty total does not rewrite (Go only clamps when total > 0)', () => {
		expect(clampRecapOffset(0, 10)).toBe(10);
	});

	test('custom page size', () => {
		expect(clampRecapOffset(11, 40, 5)).toBe(10);
	});
});

describe('recapPageRequest', () => {
	const addr = normalizeTaskAddress({
		stream: 's',
		instance: 'i',
		jobId: 'j',
		jobInstanceId: 'ji',
		taskId: 't'
	});

	test('always sets SPA page size; clamps when total known', () => {
		expect(recapPageRequest(addr, 40, 25)).toEqual({
			stream: 's',
			instance: 'i',
			jobId: 'j',
			taskId: 't',
			jobInstanceId: 'ji',
			page: { limit: RECAP_PAGE_SIZE, offset: 20 }
		});
	});

	test('unknown total keeps max(0, offset)', () => {
		expect(recapPageRequest(addr, -2)).toMatchObject({
			page: { limit: RECAP_PAGE_SIZE, offset: 0 }
		});
		expect(recapPageRequest(addr, 40)).toMatchObject({
			page: { limit: RECAP_PAGE_SIZE, offset: 40 }
		});
	});
});

describe('recapPager', () => {
	test('hidden when every row fits on one page', () => {
		expect(recapPager(0, 0)).toBeNull();
		expect(recapPager(10, 0)).toBeNull();
	});

	test('first, middle, and last page offsets', () => {
		expect(recapPager(25, 0)).toEqual({ page: 1, pageCount: 3, prevOffset: null, nextOffset: 10 });
		expect(recapPager(25, 10)).toEqual({ page: 2, pageCount: 3, prevOffset: 0, nextOffset: 20 });
		expect(recapPager(25, 20)).toEqual({ page: 3, pageCount: 3, prevOffset: 10, nextOffset: null });
	});

	test('offset past the end clamps to the last page', () => {
		expect(recapPager(11, 40)).toEqual({ page: 2, pageCount: 2, prevOffset: 0, nextOffset: null });
	});

	test('custom page size', () => {
		expect(recapPager(6, 5, 5)).toEqual({ page: 2, pageCount: 2, prevOffset: 0, nextOffset: null });
	});
});

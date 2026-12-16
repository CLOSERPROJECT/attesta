import { describe, expect, test } from 'vitest';

import { recapPager } from './recap-pager.js';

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

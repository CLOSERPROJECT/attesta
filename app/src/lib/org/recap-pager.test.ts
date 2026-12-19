import { describe, expect, test } from 'vitest';

import { recapPager } from './recap-pager.js';

const pager = (total: number, offset: number, limit = 7) => recapPager({ total, offset, limit });

describe('recapPager', () => {
	test('null when every row fits on one page or no page size landed', () => {
		expect(pager(0, 0)).toBeNull();
		expect(pager(7, 0)).toBeNull();
		expect(pager(25, 0, 0)).toBeNull();
	});

	test('steps by the wire limit', () => {
		expect(pager(25, 0)).toEqual({ page: 1, pageCount: 4, prevOffset: null, nextOffset: 7 });
		expect(pager(25, 7)).toEqual({ page: 2, pageCount: 4, prevOffset: 0, nextOffset: 14 });
		expect(pager(25, 21)).toEqual({ page: 4, pageCount: 4, prevOffset: 14, nextOffset: null });
	});

	test('follows a limit other than the default', () => {
		expect(pager(6, 5, 5)).toEqual({ page: 2, pageCount: 2, prevOffset: 0, nextOffset: null });
	});
});

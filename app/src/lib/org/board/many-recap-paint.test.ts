import { describe, expect, test } from 'vitest';

import { manyRecapPaint, type ManyRecapPaintEntry } from './many-recap-paint.js';

describe('manyRecapPaint', () => {
	test('empty prop forces Inbox empty regardless of cache', () => {
		expect(manyRecapPaint(true, null)).toBe('forced-empty');
		expect(manyRecapPaint(true, { status: 'loading', rowCount: 0 })).toBe('forced-empty');
		expect(manyRecapPaint(true, { status: 'ready', rowCount: 3 })).toBe('forced-empty');
		expect(manyRecapPaint(true, { status: 'error', rowCount: 0 })).toBe('forced-empty');
	});

	test('empty=false + missing/idle/loading → loading-table (never Inbox empty)', () => {
		expect(manyRecapPaint(false, null)).toBe('loading-table');
		expect(manyRecapPaint(false, { status: 'idle', rowCount: 0 })).toBe('loading-table');
		expect(manyRecapPaint(false, { status: 'loading', rowCount: 0 })).toBe('loading-table');
	});

	test('empty=false + ready with zero rows → loading-table (never Inbox empty)', () => {
		// Timeline preload of submitMany N=0 leaves ready-empty; Done-band opens
		// with empty={false} and must not paint many-recap-empty while refetching.
		expect(manyRecapPaint(false, { status: 'ready', rowCount: 0 })).toBe('loading-table');
	});

	test('empty=false + ready with rows → ready-table', () => {
		expect(manyRecapPaint(false, { status: 'ready', rowCount: 1 })).toBe('ready-table');
	});

	test('empty=false + error → error', () => {
		expect(manyRecapPaint(false, { status: 'error', rowCount: 0 })).toBe('error');
	});

	test('entry shape is status + rowCount only', () => {
		const entry: ManyRecapPaintEntry = { status: 'ready', rowCount: 0 };
		expect(manyRecapPaint(false, entry)).toBe('loading-table');
	});
});

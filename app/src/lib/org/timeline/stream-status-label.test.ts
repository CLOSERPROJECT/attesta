import { describe, expect, test } from 'vitest';

import {
	nestStatusChipVisible,
	streamStatusChipVisible,
	timelineTaskNavDisabled
} from './stream-status-label.js';

describe('streamStatusChipVisible', () => {
	test('shows available (including when role filter is on)', () => {
		expect(streamStatusChipVisible('available')).toBe(true);
	});

	test('always shows other statuses', () => {
		for (const status of ['pending', 'locked', 'done', 'terminated'] as const) {
			expect(streamStatusChipVisible(status)).toBe(true);
		}
	});

	test('empty status is hidden', () => {
		expect(streamStatusChipVisible('')).toBe(false);
	});
});

describe('nestStatusChipVisible', () => {
	test('suppresses all chips when nestStatusChips is off', () => {
		for (const status of ['available', 'locked', 'done'] as const) {
			expect(nestStatusChipVisible(status, { nestStatusChips: false })).toBe(false);
		}
	});

	test('shows available and other statuses when nest chips are on', () => {
		expect(nestStatusChipVisible('available', { nestStatusChips: true })).toBe(true);
		expect(nestStatusChipVisible('locked', { nestStatusChips: true })).toBe(true);
		expect(nestStatusChipVisible('done', { nestStatusChips: true })).toBe(true);
	});

	test('empty status is hidden', () => {
		expect(nestStatusChipVisible(null, { nestStatusChips: true })).toBe(false);
		expect(nestStatusChipVisible('', { nestStatusChips: true })).toBe(false);
	});
});

describe('timelineTaskNavDisabled', () => {
	test('only locked is disabled', () => {
		expect(timelineTaskNavDisabled('locked')).toBe(true);
		for (const status of ['available', 'pending', 'done', 'terminated', ''] as const) {
			expect(timelineTaskNavDisabled(status)).toBe(false);
		}
	});
});

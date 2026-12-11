import { describe, expect, test } from 'vitest';

import * as m from '#lib/paraglide/messages.js';

import { nestStatusChipVisible, streamStatusLabel } from './stream-status-label.js';

describe('streamStatusLabel', () => {
	test('maps known statuses to plain paraglide labels', () => {
		expect(streamStatusLabel('done')).toBe(m.stream_status_done());
		expect(streamStatusLabel('idle')).toBe(m.stream_status_idle());
		expect(streamStatusLabel('available')).toBe(m.stream_status_available());
		expect(streamStatusLabel('locked')).toBe(m.stream_status_locked());
		expect(streamStatusLabel('pending')).toBe(m.stream_status_locked());
	});

	test('uses done-by-me label when doneByMe is set on done', () => {
		expect(streamStatusLabel('done', { doneByMe: true })).toBe(m.stream_status_done_me());
		expect(streamStatusLabel('done', { doneByMe: false })).toBe(m.stream_status_done());
		expect(streamStatusLabel('idle', { doneByMe: true })).toBe(m.stream_status_idle());
	});

	test('passes through unknown statuses', () => {
		expect(streamStatusLabel('custom')).toBe('custom');
		expect(streamStatusLabel('custom', { doneByMe: true })).toBe('custom');
	});
});

describe('nestStatusChipVisible', () => {
	test('suppresses all chips when nestStatusChips is off', () => {
		for (const status of ['available', 'locked', 'done'] as const) {
			expect(nestStatusChipVisible(status, { nestStatusChips: false })).toBe(false);
		}
	});

	test('shows every status including available when nest chips are on', () => {
		for (const status of [
			'available',
			'pending',
			'locked',
			'idle',
			'done',
			'terminated'
		] as const) {
			expect(nestStatusChipVisible(status, { nestStatusChips: true })).toBe(true);
		}
	});

	test('empty status is hidden', () => {
		expect(nestStatusChipVisible(null, { nestStatusChips: true })).toBe(false);
		expect(nestStatusChipVisible('', { nestStatusChips: true })).toBe(false);
	});
});

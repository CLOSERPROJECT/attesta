import { describe, expect, test } from 'vitest';

import * as m from '#lib/paraglide/messages.js';

import { streamStatusLabel } from './stream-status-label.js';

describe('streamStatusLabel', () => {
	test('maps known statuses to plain paraglide labels', () => {
		expect(streamStatusLabel('done')).toBe(m.stream_status_done());
		expect(streamStatusLabel('idle')).toBe(m.stream_status_idle());
		expect(streamStatusLabel('todo')).toBe(m.stream_status_todo());
		expect(streamStatusLabel('active')).toBe(m.stream_status_active());
		expect(streamStatusLabel('upcoming')).toBe(m.stream_status_upcoming());
	});

	test('uses done-by-me label when doneByMe is set on done', () => {
		expect(streamStatusLabel('done', { doneByMe: true })).toBe(m.stream_status_done_me());
		expect(streamStatusLabel('done', { doneByMe: false })).toBe(m.stream_status_done());
		expect(streamStatusLabel('idle', { doneByMe: true })).toBe(m.stream_status_idle());
	});

	test('a Task left undone in an ended instance is not upcoming', () => {
		expect(streamStatusLabel('upcoming', { ended: true })).toBe(m.stream_status_not_done());
		expect(streamStatusLabel('done', { ended: true })).toBe(m.stream_status_done());
	});

	test('passes through unknown statuses', () => {
		expect(streamStatusLabel('custom')).toBe('custom');
		expect(streamStatusLabel('custom', { doneByMe: true })).toBe('custom');
	});
});

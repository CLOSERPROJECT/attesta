import { describe, expect, test } from 'vitest';

import {
	formatSubmissionTimestamp,
	formatSubmissionUser,
	recapGroupValueKey,
	recapRowMatchesSubmissionId,
	recapTableSegments
} from './submission-table.js';
import type { TaskRecapRow } from './task-recap-port.js';

function row(key: string, material?: string): TaskRecapRow {
	return {
		key,
		cells: material === undefined ? {} : { material },
		submissionId: key,
		timestamp: key,
		userId: 'ada',
		userName: 'Ada'
	};
}

describe('submission-table helpers', () => {
	test('formatSubmissionTimestamp localizes a parseable ISO string', () => {
		const raw = '2024-01-15T14:30:00Z';
		const out = formatSubmissionTimestamp(raw, 'en-US');
		expect(out).not.toBe(raw);
		expect(out).not.toBe('—');
		expect(out).toMatch(/2024/);
	});

	test('formatSubmissionTimestamp follows the locale it is given', () => {
		const raw = '2024-01-15T14:30:00Z';
		expect(formatSubmissionTimestamp(raw, 'it')).toMatch(/gen/);
		expect(formatSubmissionTimestamp(raw, 'en')).toMatch(/Jan/);
	});

	test('formatSubmissionTimestamp empty and invalid', () => {
		expect(formatSubmissionTimestamp('')).toBe('—');
		expect(formatSubmissionTimestamp('not-a-date')).toBe('not-a-date');
	});

	test('formatSubmissionUser prefers userName over userId', () => {
		expect(formatSubmissionUser({ userId: 'id-1', userName: 'Ada' })).toBe('Ada');
		expect(formatSubmissionUser({ userId: 'id-1' })).toBe('id-1');
		expect(formatSubmissionUser({ userId: '', userName: '' })).toBe('—');
	});

	test('recapRowMatchesSubmissionId matches submissionId', () => {
		const id = '2026-11-13T12:00:01Z';
		expect(recapRowMatchesSubmissionId({ submissionId: id }, id)).toBe(true);
		expect(recapRowMatchesSubmissionId({ submissionId: '2026-11-13T12:00:00Z' }, id)).toBe(false);
		expect(recapRowMatchesSubmissionId({ submissionId: id }, undefined)).toBe(false);
		expect(recapRowMatchesSubmissionId({ submissionId: id }, '')).toBe(false);
	});

	test('recapGroupValueKey treats absent/null as empty', () => {
		expect(recapGroupValueKey(undefined)).toBe('');
		expect(recapGroupValueKey(null)).toBe('');
		expect(recapGroupValueKey('Glass')).toBe('Glass');
		expect(recapGroupValueKey(false)).toBe('false');
	});

	test('recapTableSegments without groupBy is rows only', () => {
		const rows = [row('a', 'Glass'), row('b', 'Plastic')];
		expect(recapTableSegments({ rows })).toEqual([
			{ kind: 'row', row: rows[0] },
			{ kind: 'row', row: rows[1] }
		]);
	});

	test('recapTableSegments inserts headers on group value change', () => {
		const rows = [row('g1', 'Glass'), row('g2', 'Glass'), row('p1', 'Plastic'), row('empty')];
		const segments = recapTableSegments({ rows, groupBy: 'material' });
		expect(segments.map((s) => (s.kind === 'group' ? `h:${s.label}` : `r:${s.row.key}`))).toEqual([
			'h:Glass',
			'r:g1',
			'r:g2',
			'h:Plastic',
			'r:p1',
			'h:—',
			'r:empty'
		]);
	});
});

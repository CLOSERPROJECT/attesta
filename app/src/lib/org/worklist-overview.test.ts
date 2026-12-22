import { describe, expect, test } from 'vitest';

import * as m from '#lib/paraglide/messages.js';

import {
	formatFactValue,
	formatSubmissionCount,
	manySubmitRecapNeedsFetch,
	manySubmitRecapVisible,
	recapBoolAriaLabel
} from './worklist-overview.js';

describe('worklist-overview helpers (Task chrome)', () => {
	test('formatFactValue stringifies non-bool recap values', () => {
		expect(formatFactValue(null)).toBe('—');
		expect(formatFactValue('x')).toBe('x');
		expect(formatFactValue(42)).toBe('42');
		expect(formatFactValue({ a: 1 })).toBe('{"a":1}');
	});

	test('formatFactValue prints a file by name and size, never its fields', () => {
		const file = { fileId: 'f1', name: 'a.pdf', type: '', size: 2048, sha256: 'ab' };
		expect(formatFactValue(file)).toBe('a.pdf (2 KB)');
		expect(formatFactValue([file, file])).toBe('a.pdf (2 KB), a.pdf (2 KB)');
		expect(formatFactValue({ plan: file, note: 'x' })).toBe('{"plan":"a.pdf (2 KB)","note":"x"}');
	});

	test('recapBoolAriaLabel maps boolean via Paraglide', () => {
		expect(recapBoolAriaLabel(true)).toBe(m.recap_bool_yes());
		expect(recapBoolAriaLabel(false)).toBe(m.recap_bool_no());
	});

	test('manySubmitRecapVisible is submit === many', () => {
		expect(manySubmitRecapVisible('many')).toBe(true);
		expect(manySubmitRecapVisible('once')).toBe(false);
		expect(manySubmitRecapVisible(undefined)).toBe(false);
	});

	test('manySubmitRecapNeedsFetch requires many + count > 0', () => {
		expect(manySubmitRecapNeedsFetch('many', 2)).toBe(true);
		expect(manySubmitRecapNeedsFetch('many', 0)).toBe(false);
		expect(manySubmitRecapNeedsFetch(undefined, 3)).toBe(false);
	});

	test('formatSubmissionCount uses Paraglide one/many', () => {
		expect(formatSubmissionCount(1)).toBe(m.submission_count_one({ count: 1 }));
		expect(formatSubmissionCount(3)).toBe(m.submission_count_many({ count: 3 }));
	});
});

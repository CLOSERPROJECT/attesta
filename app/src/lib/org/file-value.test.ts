import { describe, expect, test } from 'vitest';

import { filesIn, formatFileSize } from './file-value.js';

const file = { fileId: 'f1', name: 'a.pdf', type: 'application/pdf', size: 3, sha256: 'ab' };

describe('file values', () => {
	test('one file and a list read the same', () => {
		expect(filesIn(file)).toEqual([file]);
		expect(filesIn([file, file])).toHaveLength(2);
		for (const other of [undefined, null, 'x', [], {}, { fileId: '' }, { name: 'a' }]) {
			expect(filesIn(other)).toEqual([]);
		}
	});

	test('sizes are short, in the words of the reader', () => {
		expect(formatFileSize(0, { locale: 'en' })).toBe('1 KB');
		expect(formatFileSize(350 * 1024, { locale: 'en' })).toBe('350 KB');
		expect(formatFileSize(1.25 * 1024 * 1024, { locale: 'it' })).toBe('1,3 MB');
		expect(formatFileSize(25 * 1024 * 1024, { locale: 'en' })).toBe('25 MB');
	});

	test('a file just over the limit does not read as the limit', () => {
		const over = 25 * 1024 * 1024 + 1;
		expect(formatFileSize(over, { locale: 'en', round: 'up' })).toBe('25.1 MB');
	});
});

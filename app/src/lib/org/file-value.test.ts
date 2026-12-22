import { describe, expect, test } from 'vitest';

import { fileHref, filesIn, formatFileSize, holdsFile } from './file-value.js';

const file = { fileId: 'f1', name: 'a.pdf', type: 'application/pdf', size: 3, sha256: 'ab' };

describe('file values', () => {
	test('one file and a list read the same', () => {
		expect(filesIn(file)).toEqual([file]);
		expect(filesIn([file, file])).toHaveLength(2);
		for (const other of [undefined, null, 'x', [], {}, { fileId: '' }, { name: 'a' }]) {
			expect(filesIn(other)).toEqual([]);
		}
	});

	test('a file is found at any depth', () => {
		expect(holdsFile([{ panels: [{ shot: file }] }])).toBe(true);
		for (const other of [null, 'x', { a: [1, { b: null }] }]) expect(holdsFile(other)).toBe(false);
	});

	test('the link names the instance that shows the file, and the Organization a platform admin reads', () => {
		const scope = { stream: 's 1', instance: 'J-1', jobId: 'ignored' };
		expect(fileHref(file, scope)).toBe('/api/org/files/f1?stream=s+1&instance=J-1');
		expect(fileHref(file, scope, 'acme')).toBe(
			'/api/org/files/f1?stream=s+1&instance=J-1&org=acme'
		);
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

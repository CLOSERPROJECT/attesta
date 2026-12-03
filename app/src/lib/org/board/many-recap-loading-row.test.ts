import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, test } from 'vitest';

describe('many-recap loading-row wire', () => {
	test('BoardManyRecap uses paint selector and loading-table mode', () => {
		const src = readFileSync(join(import.meta.dirname, 'board-many-recap.svelte'), 'utf8');
		expect(src).toContain('manyRecapPaint');
		expect(src).toContain('loading-table');
		expect(src).toContain('loading={true}');
		expect(src).not.toContain('many-recap-loading');
	});

	test('ManySubmissionsTable paints many-recap-loading-row when loading', () => {
		const src = readFileSync(
			join(import.meta.dirname, '../many-submissions-table.svelte'),
			'utf8'
		);
		expect(src).toContain('loading');
		expect(src).toContain('data-testid="many-recap-loading-row"');
	});
});

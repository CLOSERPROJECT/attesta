import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, test } from 'vitest';

describe('many-recap loading-row wire', () => {
	test('BoardManyRecap owns loading via ManyRecapStatus outside scroll host', () => {
		const src = readFileSync(join(import.meta.dirname, 'board-many-recap.svelte'), 'utf8');
		expect(src).toContain('manyRecapPaint');
		expect(src).toContain('loading-table');
		expect(src).toContain('ManyRecapStatus');
		expect(src).toContain('variant="loading"');
		expect(src).toContain('many-recap-table-scroll');
		expect(src).not.toContain('loading={true}');

		const loadingBranch = src.match(
			/\{:else if paint === 'loading-table'\}([\s\S]*?)\{:else if paint === 'error'\}/
		)?.[1];
		expect(loadingBranch).toBeTruthy();
		expect(loadingBranch).toContain('ManyRecapStatus');
		expect(loadingBranch).not.toContain('many-recap-table-scroll');

		const readyBranch = src.match(
			/\{:else if entry\}([\s\S]*?)\{\/if\}/
		)?.[1];
		expect(readyBranch).toBeTruthy();
		expect(readyBranch).toContain('many-recap-table-scroll');
		expect(readyBranch).toContain('ManySubmissionsTable');
	});

	test('ManyRecapStatus maps loading to many-recap-loading-row testid', () => {
		const src = readFileSync(join(import.meta.dirname, 'many-recap-status.svelte'), 'utf8');
		expect(src).toContain("'many-recap-loading-row'");
		expect(src).toContain("variant === 'loading'");
		expect(src).toContain('@lucide/svelte/icons/loader-circle');
	});

	test('ManySubmissionsTable has no loading branch', () => {
		const src = readFileSync(
			join(import.meta.dirname, '../many-submissions-table.svelte'),
			'utf8'
		);
		expect(src).not.toContain('loading');
		expect(src).not.toContain('many-recap-loading-row');
		expect(src).toContain('data-testid="many-recap-empty-row"');
	});
});

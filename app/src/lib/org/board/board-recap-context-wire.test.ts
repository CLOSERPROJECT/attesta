import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, test } from 'vitest';

const leaves = [
	'board-many-recap.svelte',
	'many-recap-done-band.svelte',
	'board-once-recap.svelte',
	'embedded-task-panel.svelte'
] as const;

describe('board recap cache context wire', () => {
	test('leaves read via getBoardRecapCache (not singleton import)', () => {
		for (const file of leaves) {
			const src = readFileSync(join(import.meta.dirname, file), 'utf8');
			expect(src, file).toContain('getBoardRecapCache');
			expect(src, file).not.toMatch(
				/import\s*\{[^}]*\bboardRecapCache\b[^}]*\}\s*from\s*'\.\/board-recap-cache/
			);
		}
	});

	test('dev many-recap lab sets an injected cache', () => {
		const src = readFileSync(
			join(import.meta.dirname, '../../router/dev-many-recap.svelte'),
			'utf8'
		);
		expect(src).toContain('setBoardRecapCache');
		expect(src).toContain('createBoardRecapCache');
		expect(src).toContain('putLoading');
		expect(src).toContain('putError');
		expect(src).toContain('ManyRecapDoneBand');
		expect(src).toContain('BoardManyRecap');
		expect(src).toContain('formActive={true}');
		/* Plain column: BoardManyRecap direct under lab shell (no band). */
		expect(src).toMatch(
			/title=\{`Plain · \$\{row\.label\}`\}>\s*<BoardManyRecap/s
		);
		expect(src).toContain('muted={false}');
	});
});

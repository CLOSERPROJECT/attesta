import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, test } from 'vitest';

const leaves = [
	'timeline-many-recap.svelte',
	'many-recap-done-band.svelte',
	'timeline-once-recap.svelte',
	'embedded-task-panel.svelte'
] as const;

describe('timeline recap cache context wire', () => {
	test('leaves read via getTimelineRecapCache (not singleton import)', () => {
		for (const file of leaves) {
			const src = readFileSync(join(import.meta.dirname, file), 'utf8');
			expect(src, file).toContain('getTimelineRecapCache');
			expect(src, file).not.toMatch(
				/import\s*\{[^}]*\btimelineRecapCache\b[^}]*\}\s*from\s*'\.\/timeline-recap-cache/
			);
		}
	});

	test('dev many-recap lab sets an injected cache', () => {
		const src = readFileSync(
			join(import.meta.dirname, '../../router/dev-many-recap.svelte'),
			'utf8'
		);
		expect(src).toContain('setTimelineRecapCache');
		expect(src).toContain('createTimelineRecapCache');
		expect(src).toContain('putLoading');
		expect(src).toContain('putError');
		expect(src).toContain('ManyRecapDoneBand');
		expect(src).toContain('TimelineManyRecap');
		expect(src).toContain('composerVisible={true}');
		/* Plain column: TimelineManyRecap direct under lab shell (no band). */
		expect(src).toMatch(/title=\{`Plain · \$\{row\.label\}`\}>\s*<TimelineManyRecap/s);
		expect(src).toContain('muted={false}');
	});

	test('embedded panel stays an adapter: no port, pager or slice helpers; busy via cache', () => {
		const src = readFileSync(join(import.meta.dirname, 'embedded-task-panel.svelte'), 'utf8');
		expect(src).not.toMatch(/task-recap-port|http-task-recap|recap-pager|recapPager/);
		expect(src).not.toMatch(/\.slice\(|\.filter\(|clampRecap|RECAP_PAGE_SIZE|\.expanded\b/);
		expect(src).toContain('recapCache.busy(address)');
		expect(src).toContain('recapCache.showActiveScope()');
		expect(src).not.toMatch(/scopeLoading|pendingOffset|showPage|showFirstPage/);
	});
});

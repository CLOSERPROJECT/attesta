import { describe, expect, test } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

describe('RecapGroupTabs material palette chrome', () => {
	test('renders role-chroma swatch when group palette is present', () => {
		const src = readFileSync(join(import.meta.dirname, 'recap-group-tabs.svelte'), 'utf8');
		expect(src).toContain('role-chroma-swatch');
		expect(src).toContain('data-role-palette={palette}');
		expect(src).toContain('isRolePaletteName');
		expect(src).toMatch(/class=\{\[/);
		expect(src).not.toMatch(/class="[^"]*\{/);
	});
});

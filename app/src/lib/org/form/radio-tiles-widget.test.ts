import { describe, expect, test } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { paletteForCatalogKey } from '../role-palette-name.js';

describe('radioTilesWidget empty selection contract', () => {
	test('undefined value stays unselected: controlled checked, no bind:group', () => {
		const src = readFileSync(join(import.meta.dirname, 'radio-tiles-widget.svelte'), 'utf8');
		expect(src).not.toContain('bind:group');
		expect(src).toContain('checked={selected}');
		expect(src).toContain('mapped.current = optionValue');
		expect(src).toContain('role="radiogroup"');
		expect(src).toContain("inputAttributes(ctx, config, 'radioTiles', handlers");
		expect(src).toContain('paletteForCatalogKey');
		expect(src).toContain('role-chroma-swatch');
		expect(src).toContain('data-role-palette');
		expect(src).toContain('role-chroma-scope');
		expect(src).not.toMatch(/feragame|lotId|containerReg|Polvere/);
	});
});

describe('paletteForCatalogKey', () => {
	const catalogs = {
		materials: [
			{ key: 'plastica', label: 'Plastica', color: 'orange' },
			{ key: 'glass', label: 'Glass', color: '#00ffff' },
			{ key: 'bare', label: 'Bare' }
		]
	};

	test('joins option key to catalog row color when valid', () => {
		expect(paletteForCatalogKey(catalogs, 'plastica')).toBe('orange');
	});

	test('omits invalid hex and missing color', () => {
		expect(paletteForCatalogKey(catalogs, 'glass')).toBeUndefined();
		expect(paletteForCatalogKey(catalogs, 'bare')).toBeUndefined();
		expect(paletteForCatalogKey(catalogs, 'missing')).toBeUndefined();
	});
});

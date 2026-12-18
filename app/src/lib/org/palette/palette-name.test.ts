import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { describe, expect, test } from 'vitest';

import { isPaletteName, PALETTE_NAMES, paletteForCatalogKey } from './palette-name.js';

describe('isPaletteName', () => {
	test('accepts authorable hues and rejects fallback/hex', () => {
		expect(isPaletteName('cyan')).toBe(true);
		expect(isPaletteName('fallback')).toBe(false);
		expect(isPaletteName('#00ffff')).toBe(false);
		expect(isPaletteName('')).toBe(false);
	});
});

describe('paletteForCatalogKey', () => {
	test('prefers color and accepts projected palette', () => {
		expect(
			paletteForCatalogKey({ materials: [{ key: 'a', label: 'A', color: 'blue' }] }, 'a')
		).toBe('blue');
		expect(
			paletteForCatalogKey({ materials: [{ key: 'b', label: 'B', palette: 'teal' }] }, 'b')
		).toBe('teal');
	});
});

describe('palette name list', () => {
	test('matches server/internal/palette Keys and the stylesheet selectors', () => {
		const dir = dirname(fileURLToPath(import.meta.url));
		const go = readFileSync(
			resolve(dir, '../../../../../server/internal/palette/palette.go'),
			'utf8'
		);
		const keysBlock = /var Keys = \[\]string\{([^}]*)\}/.exec(go)?.[1] ?? '';
		const goKeys = [...keysBlock.matchAll(/"([a-z]+)"/g)].map((m) => m[1]);
		expect(goKeys.length).toBeGreaterThan(0);

		expect([...PALETTE_NAMES].sort()).toEqual([...goKeys].sort());

		const css = readFileSync(resolve(dir, 'palette.css'), 'utf8');
		const cssKeys = [...css.matchAll(/\[data-palette='([a-z]+)'\]/g)].map((m) => m[1]);
		expect(new Set(cssKeys)).toEqual(new Set([...goKeys, 'fallback']));
	});
});

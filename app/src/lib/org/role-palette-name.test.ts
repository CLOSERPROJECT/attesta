import { describe, expect, test } from 'vitest';

import { isRolePaletteName, paletteForCatalogKey } from './role-palette-name.js';

describe('isRolePaletteName', () => {
	test('accepts authorable hues and rejects fallback/hex', () => {
		expect(isRolePaletteName('cyan')).toBe(true);
		expect(isRolePaletteName('fallback')).toBe(false);
		expect(isRolePaletteName('#00ffff')).toBe(false);
		expect(isRolePaletteName('')).toBe(false);
	});
});

describe('paletteForCatalogKey', () => {
	test('prefers color and accepts projected palette', () => {
		expect(
			paletteForCatalogKey(
				{ materials: [{ key: 'a', label: 'A', color: 'blue' }] },
				'a'
			)
		).toBe('blue');
		expect(
			paletteForCatalogKey(
				{ materials: [{ key: 'b', label: 'B', palette: 'teal' }] },
				'b'
			)
		).toBe('teal');
	});
});

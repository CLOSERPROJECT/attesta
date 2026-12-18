import { describe, expect, test } from 'vitest';

import { catalogScopeOptions, resolveActiveScope, withScopeKey } from './scope-options.js';

describe('catalogScopeOptions', () => {
	test('keeps catalog order, labels and valid palettes; no counts', () => {
		const catalogs = {
			materials: [
				{ key: 'glass', label: 'Vetro', color: 'cyan' },
				{ key: 'paper', label: 'Carta', color: '#fff' },
				{ key: 'misc' }
			]
		};
		expect(catalogScopeOptions(catalogs, 'materials')).toEqual([
			{ key: 'glass', label: 'Vetro', palette: 'cyan' },
			{ key: 'paper', label: 'Carta' },
			{ key: 'misc', label: 'misc' }
		]);
	});

	test('missing catalog is empty', () => {
		expect(catalogScopeOptions({}, 'materials')).toEqual([]);
		expect(catalogScopeOptions(undefined, 'materials')).toEqual([]);
	});
});

describe('resolveActiveScope', () => {
	const options = [
		{ key: 'glass', label: 'Vetro' },
		{ key: 'plastic', label: 'Plastica' }
	];
	test('uses URL key when it names an option', () => {
		expect(resolveActiveScope(options, 'plastic')).toBe('plastic');
	});
	test('falls back to first key for absent or unknown URL key', () => {
		expect(resolveActiveScope(options, null)).toBe('glass');
		expect(resolveActiveScope(options, 'nope')).toBe('glass');
		expect(resolveActiveScope([], 'x')).toBe('');
	});
});

describe('withScopeKey', () => {
	test('refills a cleared or missing draft, keeps other fields', () => {
		expect(withScopeKey(null, 'material', 'glass')).toEqual({ material: 'glass' });
		expect(withScopeKey({ weight: 3, material: 'paper' }, 'material', 'glass')).toEqual({
			weight: 3,
			material: 'glass'
		});
	});
	test('no write when already set or key empty', () => {
		expect(withScopeKey({ material: 'glass' }, 'material', 'glass')).toBeNull();
		expect(withScopeKey(null, 'material', '')).toBeNull();
	});
});

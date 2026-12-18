import { afterEach, describe, expect, test, vi } from 'vitest';

import { resolveActiveScope, scopeFromLocation, withRecapCounts } from './scope-options.js';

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

describe('withRecapCounts', () => {
	const options = [
		{ key: 'glass', label: 'Vetro', palette: 'cyan' },
		{ key: 'paper', label: 'Carta' }
	];
	test('overlays counts by key and keeps bundle labels and order', () => {
		const recapOptions = [
			{ key: 'paper', label: 'ignored', count: 2 },
			{ key: 'glass', label: 'ignored', count: 0 }
		];
		expect(withRecapCounts(options, recapOptions)).toEqual([
			{ key: 'glass', label: 'Vetro', palette: 'cyan', count: 0 },
			{ key: 'paper', label: 'Carta', count: 2 }
		]);
	});
	test('no Recap leaves options without counts', () => {
		expect(withRecapCounts(options, undefined)).toEqual(options);
		expect(withRecapCounts(options, [{ key: 'glass', count: 1 }])[1]).toEqual(options[1]);
	});
});

describe('scopeFromLocation', () => {
	afterEach(() => vi.unstubAllGlobals());
	test('reads ?scope= and is null without a location', () => {
		expect(scopeFromLocation()).toBeNull();
		vi.stubGlobal('location', { search: '?task=x&scope=cavi' });
		expect(scopeFromLocation()).toBe('cavi');
	});
});

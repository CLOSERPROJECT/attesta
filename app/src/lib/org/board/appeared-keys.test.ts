import { describe, expect, test } from 'vitest';

import { absorbAppearedKeys } from './appeared-keys.js';

describe('absorbAppearedKeys', () => {
	test('null seen seeds next without appearing', () => {
		const { seen, appeared } = absorbAppearedKeys(null, ['a', 'b']);
		expect(appeared).toEqual([]);
		expect([...seen].sort()).toEqual(['a', 'b']);
	});

	test('empty next with null seen stays unseeded', () => {
		const { seen, appeared } = absorbAppearedKeys(null, []);
		expect(appeared).toEqual([]);
		expect(seen).toBeNull();
	});

	test('keys already seen do not appear', () => {
		const prior = new Set(['a', 'b']);
		const { seen, appeared } = absorbAppearedKeys(prior, ['a', 'b']);
		expect(appeared).toEqual([]);
		expect([...seen].sort()).toEqual(['a', 'b']);
	});

	test('new keys appear; removed keys stay in seen', () => {
		const prior = new Set(['a', 'b']);
		const { seen, appeared } = absorbAppearedKeys(prior, ['b', 'c']);
		expect(appeared).toEqual(['c']);
		expect([...seen].sort()).toEqual(['a', 'b', 'c']);
	});

	test('duplicate next keys appear once', () => {
		const prior = new Set(['a']);
		const { seen, appeared } = absorbAppearedKeys(prior, ['b', 'b', 'a']);
		expect(appeared).toEqual(['b']);
		expect([...seen].sort()).toEqual(['a', 'b']);
	});
});

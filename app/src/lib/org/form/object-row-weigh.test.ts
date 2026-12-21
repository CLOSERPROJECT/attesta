import { describe, expect, it } from 'vitest';
import { objectRowMapColumnKeys } from './object-row-weigh.js';

describe('objectRowMapColumnKeys', () => {
	// JSON from the server lists properties alphabetically.
	const properties = { alpha: {}, bravo: {}, zulu: {} };

	it('follows the row uiSchema order', () => {
		const uiSchema = { 'ui:options': { order: ['zulu', 'alpha', '*'] } };
		expect(objectRowMapColumnKeys(properties, uiSchema)).toEqual(['zulu', 'alpha', 'bravo']);
	});

	it('keeps the schema order without one', () => {
		expect(objectRowMapColumnKeys(properties, {})).toEqual(['alpha', 'bravo', 'zulu']);
	});
});

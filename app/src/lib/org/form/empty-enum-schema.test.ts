/**
 * Provisional upcoming weigh (and any enumReads with zero rows) must not ship
 * `"enum": []` — Ajv treats empty enum as invalid schema and createForm throws,
 * which unmounts the whole timeline into SvelteKit's 500 page.
 */
import { describe, expect, test } from 'vitest';
import type { Schema } from '@sjsf/form';
import { createAjvFormValidator } from './ajv-form-validator.js';

function weighLikeSchema(palletEnum: unknown): Schema {
	const palletId: Record<string, unknown> = {
		type: 'string',
		title: 'Bancale'
	};
	if (palletEnum !== undefined) {
		palletId.enum = palletEnum;
	}
	return {
		type: 'object',
		properties: {
			palletId,
			weight: { type: 'number', exclusiveMinimum: 0 }
		},
		required: ['palletId', 'weight']
	} as Schema;
}

describe('empty enum schema (provisional weigh preview)', () => {
	test('Ajv rejects empty enum array (would 500 the timeline)', () => {
		const validator = createAjvFormValidator();
		const schema = weighLikeSchema([]);
		expect(() => validator.isValid(schema, schema, {})).toThrow(/schema is invalid|enum/i);
	});

	test('omitted enum (Go empty enumReads) does not invalidate schema', () => {
		const validator = createAjvFormValidator();
		const schema = weighLikeSchema(undefined);
		// Value may fail required fields; schema compile must not throw.
		expect(() => validator.isValid(schema, schema, {})).not.toThrow();
	});
});

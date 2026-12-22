import { readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { Ajv } from 'ajv';
import { pathFromLocation } from '@sjsf/form/core';
import { describe, expect, test } from 'vitest';

import { FORM_AJV_OPTIONS } from './ajv-form-validator.js';

/**
 * What the form's validator says about each case. The server reads the same file
 * (`form_schema_test.go`), so neither side can change alone. After a change that is meant:
 * `UPDATE_FORM_SCHEMA=1 bun run test:unit --run form-schema-parity`, then the Go test.
 */
const file = join(process.cwd(), '../server/internal/org/testdata/form_schema.json');

type SchemaError = { path: (string | number)[]; keyword: string; params: unknown };
type Case = { name: string; schema: object; value: object; errors: SchemaError[] };

const cases: Case[] = JSON.parse(readFileSync(file, 'utf8'));

function ajvErrors({ schema, value }: Case): SchemaError[] {
	const validate = new Ajv(FORM_AJV_OPTIONS).compile(schema);
	validate(value);
	return (
		(validate.errors ?? [])
			// The form drops `if` too: it only repeats that its branch failed.
			.filter(({ keyword }) => keyword !== 'if')
			.map(({ instancePath, keyword, params }) => ({
				path: pathFromLocation(instancePath, value),
				keyword,
				params
			}))
	);
}

if (process.env.UPDATE_FORM_SCHEMA) {
	const lines = cases.map((entry) => JSON.stringify({ ...entry, errors: ajvErrors(entry) }));
	writeFileSync(file, `[\n${lines.join(',\n')}\n]\n`);
}

describe('the form and the server read a schema alike', () => {
	test.skipIf(process.env.UPDATE_FORM_SCHEMA).each(cases)('$name', (entry) => {
		expect(ajvErrors(entry)).toEqual(entry.errors);
	});
});

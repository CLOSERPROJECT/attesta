import type { Schema } from '@sjsf/form';
import { describe, expect, test } from 'vitest';

import * as m from '#lib/paraglide/messages.js';

import { createAjvFormValidator } from './ajv-form-validator.js';
import { serverErrors, stillHeld, holdErrors } from './server-errors.js';

const schema = {
	type: 'object',
	required: ['code', 'weight'],
	properties: {
		code: { type: 'string' },
		weight: { type: 'number', minimum: 0 }
	}
} as Schema;

const schemaRefusal = (fields: object[]) => ({ fields }) as never;

describe('server errors of a schema refusal', () => {
	test.each(['en', 'it'] as const)('are worded as the form words them (%s)', (locale) => {
		const sent = { weight: -1 };
		const local = createAjvFormValidator<Record<string, unknown>>(undefined, locale);
		const expected = local.validateFormValue(schema, sent).errors;

		const told = serverErrors(
			'schema',
			schemaRefusal([
				{ path: [], keyword: 'required', params: { missingProperty: 'code' } },
				{ path: ['weight'], keyword: 'minimum', params: { comparison: '>=', limit: 0 } }
			]),
			// The form holds a value it accepts.
			{ code: 'A', weight: 3 },
			locale
		);

		expect(told).toEqual(expected);
		expect(told[0]!.message).toBe(m.form_required({}, { locale }));
	});

	test('leave out if, which only repeats its branch', () => {
		const told = serverErrors(
			'schema',
			schemaRefusal([{ path: [], keyword: 'if', params: { failingKeyword: 'then' } }]),
			{},
			'en'
		);
		expect(told).toEqual([]);
	});

	test('name a property that is not part of the form', () => {
		const told = serverErrors(
			'schema',
			schemaRefusal([
				{
					path: ['weights'],
					keyword: 'additionalProperties',
					params: { additionalProperty: 'PAL-3' }
				}
			]),
			{ weights: { 'PAL-3': 1 } },
			'en'
		);
		expect(told.map(({ path }) => path)).toEqual([['weights', 'PAL-3']]);
	});

	test.each(['en', 'it'] as const)(
		'say for a person that what was offered is gone (%s)',
		(locale) => {
			const told = serverErrors(
				'schema',
				schemaRefusal([
					{ path: ['pallet'], keyword: 'enum', params: { allowedValues: ['PAL-2'] } },
					{
						path: ['weights'],
						keyword: 'additionalProperties',
						params: { additionalProperty: 'PAL-3' }
					}
				]),
				{ pallet: 'PAL-1', weights: { 'PAL-3': 1 } },
				locale
			);
			expect(told.map(({ message }) => message)).toEqual([
				m.form_choice_gone({}, { locale }),
				m.form_part_gone({}, { locale })
			]);
		}
	);

	test.each(['en', 'it'] as const)('say that there is nothing to choose (%s)', (locale) => {
		const told = serverErrors(
			'schema',
			schemaRefusal([{ path: ['pallet'], keyword: 'enum', params: { allowedValues: [] } }]),
			{ pallet: 'PAL-1' },
			locale
		);
		expect(told.map(({ message }) => message)).toEqual([m.form_nothing_to_choose({}, { locale })]);
	});

	test('put a list nobody filled in on the list, once', () => {
		const told = serverErrors(
			'schema',
			schemaRefusal([
				{ path: ['names', 0], keyword: 'type', params: { type: 'string' } },
				{ path: ['names', 1], keyword: 'type', params: { type: 'string' } }
			]),
			{ names: [null, null] },
			'en'
		);
		expect(told).toEqual([{ path: ['names'], message: m.form_required({}, { locale: 'en' }) }]);
	});
});

describe('server errors of a file refusal', () => {
	test('go on the file field of the row, without naming it again', () => {
		const told = serverErrors(
			'file-too-many',
			{ field: ['lots', 'reports'], label: 'Reports', row: [2], max: 2 },
			{ lots: [{}, { reports: [] }] },
			'en'
		);
		expect(told).toEqual([
			{ path: ['lots', 1, 'reports'], message: m.refusal_file_too_many({ max: 2 }) }
		]);
	});

	test('follow lists inside lists', () => {
		const told = serverErrors(
			'file-expired',
			{ field: ['visits', 'checks', 'photo'], row: [1, 3] },
			{ visits: [{ checks: [{}, {}, { photo: {} }] }] },
			'en'
		);
		expect(told.map(({ path }) => path)).toEqual([['visits', 0, 'checks', 2, 'photo']]);
	});

	test.each([
		['closed', {}],
		['input-too-many', { field: ['lot', 'from'], link: 'https://x', max: 1 }],
		['invalid-value', { field: ['lot', 'from'], id: 'L-1' }]
	])('%s is not about a field of the form', (code, details) => {
		expect(serverErrors(code, details, {}, 'en')).toEqual([]);
	});
});

test('a missing reason goes on its field', () => {
	const told = serverErrors(
		'reason-required',
		{ field: ['rejectionReason'], label: 'Reason' },
		{ decision: 'rejected' },
		'en'
	);
	expect(told).toEqual([{ path: ['rejectionReason'], message: m.refusal_reason_required() }]);
});

describe('holding what the server refused', () => {
	const errors = [
		{ path: ['weight'], message: 'too low' },
		{ path: ['code'], message: 'required' }
	];

	test('an error stays while its value does, whatever else is edited', () => {
		const held = holdErrors(errors, { code: 'A', weight: 3 });
		expect(stillHeld(held, { code: 'A', weight: 3, note: 'x' })).toEqual(held);
		expect(stillHeld(held, { code: 'A', weight: 4 }).map(({ path }) => path)).toEqual([['code']]);
		expect(stillHeld(held, { code: 'B', weight: 4 })).toEqual([]);
	});

	test('an error on a value the form does not hold stays', () => {
		const held = holdErrors([{ path: ['weights', 'PAL-3'], message: 'gone' }], {});
		expect(stillHeld(held, { note: 'x' })).toEqual(held);
	});
});

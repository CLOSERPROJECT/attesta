import { describe, expect, test } from 'vitest';
import { render } from 'svelte/server';
import { getValueSnapshot, type FormValue, type Schema, type UiSchemaRoot } from '@sjsf/form';

import * as m from '#lib/paraglide/messages.js';
import { overwriteGetLocale } from '#lib/paraglide/runtime.js';

import { createAjvFormValidator } from './ajv-form-validator.js';
import ConfigForm from './config-form.svelte';
import { createConfigForm } from './create-config-form.svelte.js';
import { askRequiredChoices } from './required-choices.js';
import { mergeSchemaDefaultsIntoFormData } from './schema-defaults.js';

function paint(property: Schema, required: boolean, fieldUi: Record<string, unknown> = {}) {
	let value: Record<string, unknown> = {};
	const form = createConfigForm(
		{
			schema: {
				type: 'object',
				required: required ? ['done'] : [],
				properties: { done: property }
			},
			uiSchema: { done: fieldUi } as UiSchemaRoot
		},
		() => value,
		(next) => (value = next),
		{ seedValue: (next) => (value = next) }
	);
	const { body } = render(ConfigForm, { props: { form } });
	form.stopFollowing?.();
	const count = (pattern: RegExp) => body.match(pattern)?.length ?? 0;
	return {
		body,
		radios: count(/role="radio"/g),
		checkboxes: count(/role="checkbox"/g),
		checked: count(/aria-checked="true"/g),
		value: () => getValueSnapshot(form)
	};
}

const boolean: Schema = { type: 'boolean', title: 'Done' };

describe('required yes/no without a default', () => {
	test.each(['en', 'it'] as const)('asks yes or no, nothing chosen (%s)', (locale) => {
		overwriteGetLocale(() => locale);
		const got = paint(boolean, true);
		expect([got.radios, got.checkboxes, got.checked]).toEqual([2, 0, 0]);
		expect(got.body).toContain(`>${m.form_yes({}, { locale })}<`);
		expect(got.body).toContain(`>${m.form_no({}, { locale })}<`);
		expect((got.value() as { done?: boolean }).done).toBeUndefined();
	});

	test.each([
		['its title', boolean, {}, 'Done'],
		[
			'the title the Config gives the control',
			boolean,
			{ 'ui:options': { title: 'All done' } },
			'All done'
		],
		['the property name', { type: 'boolean' } as Schema, {}, 'done']
	])('the group is announced with %s, as required', (_, property, fieldUi, name) => {
		const group = paint(property, true, fieldUi).body.match(/<[^>]*role="radiogroup"[^>]*>/)?.[0];
		expect(group).toContain(`aria-label="${name}"`);
		expect(group).toContain('aria-required="true"');
	});

	test('inside an array item too', () => {
		let value: Record<string, unknown> = { rows: [{}] };
		const form = createConfigForm(
			{
				schema: {
					type: 'object',
					properties: {
						rows: {
							type: 'array',
							items: { type: 'object', required: ['ok'], properties: { ok: boolean } }
						}
					}
				},
				uiSchema: {}
			},
			() => value,
			(next) => (value = next),
			{ seedValue: (next) => (value = next) }
		);
		const { body } = render(ConfigForm, { props: { form } });
		form.stopFollowing?.();
		expect(body.match(/role="radio"/g)).toHaveLength(2);
	});

	test('an optional one and one with a default stay checkboxes', () => {
		for (const got of [paint(boolean, false), paint({ ...boolean, default: false }, true)]) {
			expect([got.radios, got.checkboxes]).toEqual([0, 1]);
		}
	});

	test.each([
		{ 'ui:components': { checkboxWidget: 'switchWidget' } },
		{ 'ui:components': { checkboxWidget: 'checkboxWidget' } },
		{ 'ui:components': { booleanField: 'checkboxOnlyField' } }
	])('an authored two-state control starts as "no": %o', (fieldUi) => {
		const got = paint(boolean, true, fieldUi);
		expect(got.radios).toBe(0);
		expect((got.value() as { done?: boolean }).done).toBe(false);
	});
});

describe('a required multi-choice', () => {
	const checks: Schema = {
		type: 'array',
		uniqueItems: true,
		items: { type: 'string', enum: ['a', 'b'] }
	};
	const asking = (property: Schema, required: string[]): Schema => ({
		type: 'object',
		required,
		properties: { checks: property }
	});
	const sentForm = (form: Schema, value: Record<string, unknown>) => {
		const { schema } = askRequiredChoices(form, {});
		const opened = mergeSchemaDefaultsIntoFormData(schema, value, undefined) as FormValue;
		return createAjvFormValidator().validateFormValue(schema, opened).errors === undefined;
	};
	const sent = (property: Schema, required: string[], value: Record<string, unknown>) =>
		sentForm(asking(property, required), value);

	test('is not sent before one option is chosen, and one is enough', () => {
		expect(sent(checks, ['checks'], {})).toBe(false);
		expect(sent(checks, ['checks'], { checks: ['b'] })).toBe(true);
		expect(sent({ ...checks, minItems: 2 }, ['checks'], { checks: ['b'] })).toBe(false);
	});

	test.each(['oneOf', 'anyOf'])('options with titles, as %s, are options too', (keyword) => {
		const options = [{ const: 'a', title: 'A' }, { enum: ['b'] }];
		const titled = { ...checks, items: { type: 'string', [keyword]: options } } as Schema;
		expect(sent(titled, ['checks'], {})).toBe(false);
		expect(sent(titled, ['checks'], { checks: ['b'] })).toBe(true);
		const free = [...options, { pattern: '^c' }];
		const list = { ...checks, items: { type: 'string', [keyword]: free } } as Schema;
		expect(sent(list, ['checks'], {})).toBe(true);
	});

	test('an optional one can stay empty', () => {
		expect(sent(checks, [], {})).toBe(true);
	});

	test('one in an object is asked for only when the object is', () => {
		const site = (required: string[]): Schema => ({
			type: 'object',
			required,
			properties: { site: asking(checks, ['checks']) }
		});
		expect(sentForm(site([]), {})).toBe(true);
		expect(sentForm(site(['site']), {})).toBe(false);
		const deep = { type: 'object', properties: { outer: site(['site']) } } as Schema;
		expect(sentForm(deep, {})).toBe(true);
	});

	test('one in a row is asked for, wherever the list is', () => {
		const rows: Schema = { type: 'array', items: asking(checks, ['checks']) };
		const form: Schema = {
			type: 'object',
			properties: { site: { type: 'object', properties: { rows } } }
		};
		expect(sentForm(form, { site: { rows: [{}] } })).toBe(false);
		expect(sentForm(form, { site: { rows: [{ checks: ['a'] }] } })).toBe(true);
	});
});

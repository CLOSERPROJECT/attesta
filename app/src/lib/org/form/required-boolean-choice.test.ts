import { describe, expect, test } from 'vitest';
import { render } from 'svelte/server';
import { getValueSnapshot, type Schema, type UiSchemaRoot } from '@sjsf/form';

import * as m from '#lib/paraglide/messages.js';
import { overwriteGetLocale } from '#lib/paraglide/runtime.js';

import ConfigForm from './config-form.svelte';
import { createConfigForm } from './create-config-form.svelte.js';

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
	form.disposeLocalDraftSync?.();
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
		form.disposeLocalDraftSync?.();
		expect(body.match(/role="radio"/g)).toHaveLength(2);
	});

	test('an optional one and one with a default stay checkboxes', () => {
		for (const got of [paint(boolean, false), paint({ ...boolean, default: false }, true)]) {
			expect([got.radios, got.checkboxes]).toEqual([0, 1]);
		}
	});

	test.each([
		{ 'ui:components': { checkboxWidget: 'switchWidget' } },
		{ 'ui:components': { booleanField: 'checkboxOnlyField' } }
	])('an authored two-state control starts as "no": %o', (fieldUi) => {
		const got = paint(boolean, true, fieldUi);
		expect(got.radios).toBe(0);
		expect((got.value() as { done?: boolean }).done).toBe(false);
	});
});

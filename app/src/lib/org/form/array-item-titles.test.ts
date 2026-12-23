import { describe, expect, test } from 'vitest';
import { render } from 'svelte/server';
import type { Schema } from '@sjsf/form';

import { overwriteGetLocale } from '#lib/paraglide/runtime.js';

import ConfigForm from './config-form.svelte';
import { createConfigForm } from './create-config-form.svelte.js';

function paint(rows: Schema, data: unknown) {
	let value: Record<string, unknown> = { rows: data };
	const form = createConfigForm(
		{ schema: { type: 'object', properties: { rows } }, uiSchema: {} },
		() => value,
		(next) => (value = next),
		{ seedValue: (next) => (value = next) }
	);
	const { body } = render(ConfigForm, { props: { form } });
	form.stopFollowing?.();
	return body;
}

const row: Schema = { type: 'object', properties: { note: { type: 'string', title: 'Note' } } };

describe.each(['en', 'it'] as const)('array item titles (%s)', (locale) => {
	test('two rows are numbered from 1', () => {
		overwriteGetLocale(() => locale);
		const body = paint({ type: 'array', title: 'Lot', items: row }, [{}, {}]);
		expect(body).toContain('Lot 1');
		expect(body).toContain('Lot 2');
		expect(body).not.toMatch(/Lot-\d/);
	});

	test('a nested array numbers its own rows', () => {
		overwriteGetLocale(() => locale);
		const pallets: Schema = { type: 'array', title: 'Pallet', items: { type: 'string' } };
		const body = paint(
			{ type: 'array', title: 'Lot', items: { type: 'object', properties: { pallets } } },
			[{ pallets: ['a', 'b'] }]
		);
		expect(body).toContain('Lot 1');
		expect(body).toContain('Pallet 1');
		expect(body).toContain('Pallet 2');
		expect(body).not.toMatch(/(Lot|Pallet)-\d/);
	});

	test('fixed items keep their title, added ones are numbered from 1', () => {
		overwriteGetLocale(() => locale);
		const body = paint(
			{
				type: 'array',
				title: 'Extra',
				items: [{ type: 'string', title: 'First' }],
				additionalItems: { type: 'string', title: 'Spare' }
			},
			['a', 'b']
		);
		expect(body).toContain('First');
		expect(body).not.toContain('First 1');
		expect(body).toContain('Spare 1');
		expect(body).not.toMatch(/Spare-\d/);
	});
});

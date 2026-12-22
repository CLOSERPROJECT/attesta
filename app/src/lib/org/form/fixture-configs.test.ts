import { describe, expect, test } from 'vitest';
import { render } from 'svelte/server';
import type { Schema, UiSchemaRoot } from '@sjsf/form';
import { parse } from 'yaml';

import * as m from '#lib/paraglide/messages.js';

import ConfigForm from './config-form.svelte';
import { createConfigForm } from './create-config-form.svelte.js';

const sources = import.meta.glob<string>('$org-fixtures/**/*.yaml', {
	query: '?raw',
	import: 'default',
	eager: true
});

type Task = { file: string; id: string; schema: Schema; uiSchema: UiSchemaRoot };

function tasksIn(file: string, node: unknown, out: Task[]): Task[] {
	if (node === null || typeof node !== 'object') return out;
	const rec = node as Record<string, unknown>;
	if (typeof rec.id === 'string' && rec.schema && typeof rec.schema === 'object') {
		out.push({
			file,
			id: rec.id,
			schema: rec.schema as Schema,
			uiSchema: (rec.uiSchema ?? {}) as UiSchemaRoot
		});
	}
	for (const child of Object.values(rec)) tasksIn(file, child, out);
	return out;
}

/** One entry per object array, so fields inside array items paint too. */
function sample(schema: Schema): unknown {
	if (schema.type === 'object') {
		return Object.fromEntries(
			Object.entries(schema.properties ?? {}).flatMap(([key, child]) => {
				const value = sample(child as Schema);
				return value === undefined ? [] : [[key, value]];
			})
		);
	}
	if (schema.type !== 'array') return undefined;
	const items = schema.items as Schema | undefined;
	return items?.type === 'object' ? [sample(items)] : [];
}

const tasks = Object.entries(sources).flatMap(([file, text]) => tasksIn(file, parse(text), []));
function paint(schema: Schema, uiSchema: UiSchemaRoot, initial = sample(schema)): string {
	let value = initial as Record<string, unknown>;
	const form = createConfigForm(
		{ schema, uiSchema },
		() => value,
		(next) => (value = next),
		{ derived: {}, seedValue: (next) => (value = next) }
	);
	const { body } = render(ConfigForm, { props: { form } });
	form.disposeLocalDraftSync?.();
	return body;
}

const boxesOnlyTheBrowserRequires = (html: string) =>
	(html.match(/<input[^>]*type="checkbox"[^>]*>/g) ?? []).filter((box) => / required/.test(box));

const notFound = m.form_component_not_found({ type: '\u0000' }).split('\u0000')[1]!;

describe('every fixture Task form', () => {
	test('has a component in the theme for each field and widget', () => {
		expect(tasks.length).toBeGreaterThan(50);
		const missing = tasks.flatMap((task) => {
			const html = paint(task.schema, task.uiSchema);
			const at = html.indexOf(notFound);
			return at < 0
				? []
				: [`${task.file} ${task.id}: ${html.slice(at - 30, at + notFound.length)}`];
		});
		expect(missing).toEqual([]);
	});

	// The browser refuses to submit while such a box is empty, whatever the Config says.
	test('never makes one box of its own required', () => {
		const forced = tasks.flatMap((task) =>
			boxesOnlyTheBrowserRequires(paint(task.schema, task.uiSchema)).map(
				(box) => `${task.file} ${task.id}: ${box}`
			)
		);
		expect(forced).toEqual([]);
	});

	test('a multi-choice field offers each option and shows the chosen ones', () => {
		const html = paint(
			{
				type: 'object',
				properties: {
					streams: {
						type: 'array',
						uniqueItems: true,
						items: { type: 'string', enum: ['glass', 'copper'] }
					}
				}
			},
			{},
			{ streams: ['copper'] }
		);
		expect(html.match(/role="checkbox"/g)).toHaveLength(2);
		expect(html.match(/aria-checked="true"/g)).toHaveLength(1);
	});

	test.each([
		['a multi-choice', { type: 'array', items: { type: 'string', enum: ['a', 'b'] } }, {}, 2],
		['a switch', { type: 'boolean' }, { checkboxWidget: 'switchWidget' }, 0],
		['a check box', { type: 'boolean' }, { checkboxWidget: 'checkboxWidget' }, 1]
	])('%s that is required leaves each box free', (_, property, components, boxes) => {
		const html = paint(
			{
				type: 'object',
				required: ['checks'],
				properties: { checks: { uniqueItems: true, ...property } as Schema }
			},
			{ checks: { 'ui:components': components } } as UiSchemaRoot,
			{}
		);
		expect(html.match(/role="checkbox"/g) ?? []).toHaveLength(boxes);
		expect(boxesOnlyTheBrowserRequires(html)).toEqual([]);
	});

	test('a multi-choice is announced as a group with its title, as required', () => {
		const group = (required: string[]) =>
			paint(
				{
					type: 'object',
					required,
					properties: {
						checks: {
							type: 'array',
							title: 'Checks',
							uniqueItems: true,
							items: { type: 'string', enum: ['a', 'b'] }
						}
					}
				},
				{},
				{}
			).match(/<div role="group" data-slot="field"(?:"[^"]*"|[^>"])*>/)?.[0];
		expect(group(['checks'])).toContain('aria-label="Checks (required)"');
		expect(group([])).toContain('aria-label="Checks"');
	});
});

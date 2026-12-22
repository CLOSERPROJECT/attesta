import type { FormValue, Schema, UiSchemaRoot } from '@sjsf/form';
import { render } from 'svelte/server';
import { beforeEach, describe, expect, test } from 'vitest';

import { overwriteGetLocale } from '#lib/paraglide/runtime.js';

import { createAjvFormValidator } from './ajv-form-validator.js';
import FileUploadFixture from './file-upload-fixture.svelte';
import { mergeSchemaDefaultsIntoFormData } from './schema-defaults.js';

const text = { type: 'string' };
/** As compileFileShape in Go writes it. */
const value = {
	type: 'object',
	required: ['fileId'],
	properties: { fileId: text, name: text, type: text, sha256: text, size: { type: 'integer' } }
};
const one = (title: string) => ({ ...value, title, anyOf: [true] });
const many = (title: string) => ({
	type: 'array',
	title,
	minItems: 1,
	maxItems: 2,
	items: value,
	anyOf: [true]
});
const upload = (field: string, isMany = false) => ({
	'ui:components': { anyOfField: 'fileUploadField' },
	'ui:options': {
		fileUpload: {
			field,
			many: isMany,
			accept: ['image/*', 'application/pdf'],
			maxBytes: 5 << 20,
			...(isMany ? { max: 2 } : {})
		}
	}
});

const schema = {
	type: 'object',
	required: ['photo', 'papers', 'site'],
	properties: {
		photo: one('Photo'),
		papers: many('Papers'),
		reports: many('Reports'),
		site: { type: 'object', required: ['plan'], properties: { plan: one('Plan') } },
		panels: {
			type: 'array',
			items: { type: 'object', required: ['shot'], properties: { shot: one('Shot') } }
		}
	}
} as unknown as Schema;
const uiSchema = {
	photo: upload('photo'),
	papers: upload('papers', true),
	reports: upload('reports', true),
	site: { plan: upload('site.plan') },
	panels: { items: { shot: upload('panels[].shot') } }
} as unknown as UiSchemaRoot;

const file = (fileId: string) => ({
	fileId,
	name: `${fileId}.pdf`,
	type: 'application/pdf',
	size: 2048,
	sha256: 'ab'
});

const paint = (initial: Record<string, unknown>) =>
	render(FileUploadFixture, { props: { schema, uiSchema, value: initial } }).body;

function errorsOf(initial: Record<string, unknown>) {
	const opened = mergeSchemaDefaultsIntoFormData(schema, initial, undefined);
	const result = createAjvFormValidator(undefined, 'en').validateFormValue(
		schema,
		opened as FormValue
	);
	return { opened, errors: (result.errors ?? []).map((e) => `${e.path.join('.')}: ${e.message}`) };
}

beforeEach(() => overwriteGetLocale(() => 'en'));

describe('the value of a file field', () => {
	test('stays missing until a file is there, so required is said on the field', () => {
		const { opened, errors } = errorsOf({ panels: [{}] });
		expect(opened).toEqual({ site: {}, panels: [{}] });
		expect(errors.sort()).toEqual([
			'panels.0.shot: must have required property Shot',
			'papers: must have required property Papers',
			'photo: must have required property Photo',
			'site.plan: must have required property Plan'
		]);
	});

	test('a stored file is kept as it is and is valid', () => {
		const stored = {
			photo: file('p'),
			papers: [file('a'), file('b')],
			site: { plan: file('s') },
			panels: [{ shot: file('t') }]
		};
		expect(errorsOf(stored)).toEqual({ opened: stored, errors: [] });
	});
});

describe('the control', () => {
	test('is a native file input with a name, its types and its help', () => {
		const html = paint({});
		const input =
			html.match(/<input[^>]*aria-label="Photo \(required\): Choose a file"[^>]*>/)?.[0] ?? '';
		expect(input).toContain('type="file"');
		expect(input).toContain('accept="image/*,application/pdf"');
		expect(input).not.toContain('disabled');
		expect(input).not.toContain('multiple');
		const id = input.match(/ id="([^"]+)"/)?.[1];
		expect(html.match(new RegExp(` for="${id}"`, 'g'))).toHaveLength(2);
		const help = html.match(new RegExp(`<p id="${id}-upload-help"[^>]*>([^<]*)`))?.[1];
		expect(help).toBe('Images and PDF, up to 5 MB.');
		expect(input).toContain(`${id}-upload-help`);
		expect(html).toContain('capture="environment"');
		expect(html).toContain('aria-label="Photo (required): Take a photo"');
		expect(html).toContain('aria-label="Reports: Choose files"');
	});

	test('cannot be used without its options from the server', () => {
		const bare = { photo: { 'ui:components': { anyOfField: 'fileUploadField' } } };
		const html = render(FileUploadFixture, {
			props: {
				schema: { type: 'object', properties: { photo: one('Photo') } } as unknown as Schema,
				uiSchema: bare as unknown as UiSchemaRoot,
				value: {}
			}
		}).body;
		const inputs = html.match(/<input[^>]*type="file"[^>]*>/g) ?? [];
		expect(inputs).toHaveLength(2);
		for (const input of inputs) expect(input).toContain('disabled');
	});

	test('sits in nested objects and list rows', () => {
		const html = paint({ panels: [{}, {}] });
		expect(html.match(/data-field="panels\[\]\.shot"/g)).toHaveLength(2);
		expect(html).toContain('data-field="site.plan"');
		expect(html).not.toContain('form_component_not_found');
	});

	test('shows stored files by name and size, and closes a full list', () => {
		const html = paint({ photo: file('p'), papers: [file('a'), file('b')] });
		expect(html).toContain('p.pdf');
		expect(html).toContain('2 KB');
		expect(html).toContain('aria-label="Remove a.pdf"');
		expect(html).toContain('aria-label="Photo (required): Choose another file"');
		const papers =
			html.match(/<input[^>]*aria-label="Papers \(required\): Choose files"[^>]*>/)?.[0] ?? '';
		expect(papers).toContain('multiple');
		expect(papers).toContain('disabled');
	});
});

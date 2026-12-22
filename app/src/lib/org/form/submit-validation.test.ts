/**
 * Silent Invia: Ajv nested progress/<id> errors must become a visible path.
 */
import { describe, expect, test } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import type { Schema } from '@sjsf/form';
import { createAjvFormValidator } from './ajv-form-validator.js';
import { stillWrong } from './submit-errors.svelte.js';
import { messagesAtExactPath, messagesUnderPath, submitErrorLines } from './submit-validation.js';

const libDir = dirname(fileURLToPath(import.meta.url));

describe('submit validation visibility', () => {
	/** Concrete properties (Go projection); string-only cells reject null. */
	const stringOnlyProgress = {
		type: 'object',
		properties: {
			progress: {
				type: 'object',
				properties: {
					a: { type: 'string', enum: ['partial', 'done'] },
					b: { type: 'string', enum: ['partial', 'done'] }
				},
				additionalProperties: false
			}
		}
	} as Schema;

	test('nested progress/<id> Ajv errors are invisible with exact-path only', () => {
		const validator = createAjvFormValidator<Record<string, unknown>>();
		const result = validator.validateFormValue(stringOnlyProgress, {
			progress: { a: 'partial', b: null }
		});
		const errors = result.errors ?? [];
		expect(errors.length).toBeGreaterThan(0);
		expect(messagesAtExactPath(errors, ['progress'])).toEqual([]);
		expect(messagesUnderPath(errors, ['progress']).length).toBeGreaterThan(0);
		expect(
			submitErrorLines(errors, { schema: stringOnlyProgress, uiSchema: {} })[0],
			'the lines under Submit must name the nested path'
		).toMatch(/^progress, b: /);
	});

	test('each line names its field as the form does, with the number of its row', () => {
		const text = (title?: string) => ({ type: 'string', title });
		const schema = {
			type: 'object',
			required: ['sortingPhotos', 'field'],
			properties: {
				sortingPhotos: { ...text('Sorting photos') },
				field: text('Plot'),
				kind: text(),
				note: text('Note'),
				panels: {
					type: 'array',
					title: 'Panels',
					items: { type: 'object', required: ['id'], properties: { id: text('Panel ID') } }
				},
				rows: { type: 'array', title: 'Rows', minItems: 1, items: text() },
				tags: { type: 'array', title: 'Tags', items: text() },
				links: { type: 'array', title: 'Links', items: text() }
			},
			if: { properties: { kind: { const: 'other' } } },
			then: { required: ['why'], properties: { why: text('Reason') } }
		} as unknown as Schema;
		const uiSchema = { note: { 'ui:options': { title: 'Remarks' } } };
		const { errors = [] } = createAjvFormValidator(undefined, 'en').validateFormValue(schema, {
			kind: 'other',
			note: 3,
			panels: [{ id: 'P1' }, {}],
			rows: [],
			tags: ['a', undefined],
			links: [undefined, undefined]
		});
		expect(submitErrorLines(errors, { schema, uiSchema }).sort()).toEqual([
			'Links: This field is required.',
			'Panels 2, Panel ID: This field is required.',
			'Plot: This field is required.',
			'Reason: This field is required.',
			'Remarks: must be string',
			'Rows: This field is required.',
			'Sorting photos: This field is required.',
			'Tags 2: This field is required.'
		]);
		const it = createAjvFormValidator(undefined, 'it').validateFormValue(schema, { rows: ['a'] });
		expect(it.errors?.map((error) => error.message)).toContain('Campo obbligatorio.');
	});

	test('a list with only blank entries is asked for once', () => {
		const schema = {
			type: 'object',
			properties: { rows: { type: 'array', minItems: 2, items: { type: 'string' } } }
		} as Schema;
		const { errors } = createAjvFormValidator(undefined, 'en').validateFormValue(schema, {
			rows: [undefined, undefined]
		});
		expect(errors).toEqual([{ path: ['rows'], message: 'This field is required.' }]);
	});

	test('an error goes away with its cause, and no new field is blamed before the next submit', () => {
		const refused = [
			{ path: ['photo'], message: 'required' },
			{ path: ['rows', 1, 'id'], message: 'required' }
		];
		const now = [
			{ path: ['rows', 1, 'id'], message: 'too short' },
			{ path: ['note'], message: 'required' }
		];
		expect(stillWrong(refused, now)).toEqual([{ path: ['rows', 1, 'id'], message: 'too short' }]);
	});

	test('createConfigForm / mapTable / TaskForm wire onSubmitErrors path', () => {
		const createCfg = readFileSync(join(libDir, 'create-config-form.svelte.ts'), 'utf8');
		const mapSrc = readFileSync(join(libDir, 'map-table-field.svelte'), 'utf8');
		const task = readFileSync(join(libDir, '../task-form.svelte'), 'utf8');
		const ajvSrc = readFileSync(join(libDir, 'ajv-form-validator.ts'), 'utf8');
		const bundleSrc = readFileSync(join(libDir, 'task-form-bundle.ts'), 'utf8');
		expect(createCfg).toContain('onSubmitErrors');
		expect(mapSrc).toContain('getFieldComponent');
		expect(mapSrc).toContain('data-testid="map-table"');
		expect(mapSrc).not.toContain('rowTable');
		expect(mapSrc).not.toContain('progressEnums');
		expect(mapSrc).not.toContain('TableFormShell');
		expect(() => readFileSync(join(libDir, 'form-cell-map.ts'), 'utf8')).toThrow();
		expect(ajvSrc).not.toContain('normalizeFormCellMaps');
		expect(ajvSrc).not.toContain('form-cell-map');
		expect(bundleSrc).not.toContain('normalizeFormCellMaps');
		expect(bundleSrc).not.toContain('form-cell-map');
		expect(task).toContain('task-submit-error');
		expect(task).toContain('onSubmitErrors');
		expect(task).toContain('initialData');
		expect(task).toContain('planFromTaskFormBundle');
		expect(task).toContain('ConfigForm');
		expect(task).not.toContain('TableFormShell');
		expect(task).not.toContain('progressEnums');
		expect(task).not.toContain('compileTaskFormPlan');
		expect(task).not.toContain('seedMapTableDraft');
		expect(task).not.toContain('seedProgressDraftFromDomain');
		// Stay leave links live on once/many recap tables, not under every TaskForm.
		expect(task).not.toContain('HttpLinkStrip');
		expect(task).not.toContain('lastHttpLinks');
		expect(task).not.toContain('task-http-links');
	});
});

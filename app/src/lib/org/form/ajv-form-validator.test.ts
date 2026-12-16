import { describe, expect, test } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import type { Schema } from '@sjsf/form';
import feragameConfigYaml from '$org-fixtures/feragame-config.yaml?raw';
import { loadFeragameConfig, substepConfig } from './load-feragame-config.js';
import { createAjvFormValidator } from './ajv-form-validator.js';
/** Gated field: when mode is `dual`, `detail` is required (JSON Schema if/then). */
const ifThenSchema = {
	type: 'object',
	properties: {
		mode: { type: 'string', enum: ['single', 'dual'] },
		detail: { type: 'string' }
	},
	if: {
		properties: { mode: { const: 'dual' } },
		required: ['mode']
	},
	then: { required: ['detail'] }
} as Schema;

describe('Ajv Draft validator', () => {
	test('createConfigForm path imports @sjsf/ajv8-validator, not noop', () => {
		const src = readFileSync(join(import.meta.dirname, 'create-config-form.svelte.ts'), 'utf8');
		expect(src).toContain("from './ajv-form-validator.js'");
		expect(src).not.toContain('@sjsf/form/validators/noop');
		const factory = readFileSync(join(import.meta.dirname, 'ajv-form-validator.ts'), 'utf8');
		expect(factory).toContain('@sjsf/ajv8-validator');
		expect(factory).toContain('$data: true');
		expect(factory).toContain('messages: false');
		expect(factory).toContain('ajv-i18n/localize');
	});

	test('if/then requires gated field only when condition holds', () => {
		const validator = createAjvFormValidator<Record<string, unknown>>();

		expect(validator.isValid(ifThenSchema, ifThenSchema, { mode: 'single' })).toBe(true);
		expect(validator.isValid(ifThenSchema, ifThenSchema, { mode: 'dual', detail: 'ok' })).toBe(
			true
		);

		expect(validator.isValid(ifThenSchema, ifThenSchema, { mode: 'dual' })).toBe(false);
	});

	test('ajv-i18n localizes required errors by locale', () => {
		const schema = {
			type: 'object',
			properties: { name: { type: 'string' } },
			required: ['name']
		} as Schema;

		const itResult = createAjvFormValidator<Record<string, unknown>>(
			undefined,
			'it'
		).validateFormValue(schema, {});
		expect(itResult.errors?.some((e) => /obbligator/i.test(e.message))).toBe(true);

		const enResult = createAjvFormValidator<Record<string, unknown>>(
			undefined,
			'en'
		).validateFormValue(schema, {});
		expect(enResult.errors?.some((e) => /required/i.test(e.message))).toBe(true);
	});
});

describe('containerReg leaf Ajv', () => {
	const leaf = substepConfig(
		loadFeragameConfig(feragameConfigYaml).jobs.lot_processing,
		'containerReg'
	);
	const schema = (leaf?.schema ?? null) as Schema | null;
	const uiSchema = (leaf?.uiSchema ?? null) as Record<string, unknown> | null;
	const validator = createAjvFormValidator<Record<string, unknown>>();

	test('material gates weight via dependencies; no material arrays / dualSources', () => {
		expect(schema).toBeTruthy();
		expect(schema).not.toHaveProperty('if');
		const props = (schema as { properties?: Record<string, unknown> }).properties ?? {};
		expect(props).toHaveProperty('material');
		expect(props).toHaveProperty('continuesContainerId');
		expect(props).toHaveProperty('priorBinWeight');
		expect(props).not.toHaveProperty('weight');
		expect(props).not.toHaveProperty('incomplete');
		expect(props).not.toHaveProperty('polvereDiVetro');
		expect(props).not.toHaveProperty('sourceLotId');
		expect(props).not.toHaveProperty('secondarySourceLotId');
		expect(props).not.toHaveProperty('dualSources');

		const deps = (schema as { dependencies?: Record<string, unknown> }).dependencies ?? {};
		const matDep = deps.material as
			| {
					required?: string[];
					properties?: Record<string, { exclusiveMinimum?: unknown }>;
			  }
			| undefined;
		expect(matDep?.required).toEqual(['weight']);
		expect(matDep?.properties).toHaveProperty('weight');
		expect(matDep?.properties).toHaveProperty('incomplete');
		expect(matDep?.properties?.weight?.exclusiveMinimum).toEqual({ $data: '1/priorBinWeight' });

		expect(validator.isValid(schema!, schema!, {})).toBe(false);
		expect(validator.isValid(schema!, schema!, { material: 'polvereDiVetro' })).toBe(false);
		expect(
			validator.isValid(schema!, schema!, {
				material: 'polvereDiVetro',
				weight: 10,
				priorBinWeight: 0,
				incomplete: false
			})
		).toBe(true);
		expect(
			validator.isValid(schema!, schema!, {
				material: 'polvereDiVetro',
				weight: 10,
				continuesContainerId: 'C-1',
				priorBinWeight: 0,
				incomplete: false
			})
		).toBe(true);
	});

	test('exclusiveMinimum vs priorBinWeight rejects ≤ prior and allows when no prior', () => {
		expect(
			validator.isValid(schema!, schema!, {
				material: 'polvereDiVetro',
				weight: 1,
				priorBinWeight: 199,
				incomplete: false
			})
		).toBe(false);
		expect(
			validator.isValid(schema!, schema!, {
				material: 'polvereDiVetro',
				weight: 199,
				priorBinWeight: 199,
				incomplete: false
			})
		).toBe(false);
		expect(
			validator.isValid(schema!, schema!, {
				material: 'polvereDiVetro',
				weight: 200,
				priorBinWeight: 199,
				incomplete: false
			})
		).toBe(true);
		expect(
			validator.isValid(schema!, schema!, {
				material: 'polvereDiVetro',
				weight: 10,
				priorBinWeight: 0,
				incomplete: false
			})
		).toBe(true);
		// Ajv skips $data exclusiveMinimum when the referenced value is absent.
		expect(
			validator.isValid(schema!, schema!, {
				material: 'polvereDiVetro',
				weight: 10,
				incomplete: false
			})
		).toBe(true);
	});

	test('continuesContainerId authored as hiddenField (not RJSF ui:widget)', () => {
		expect(uiSchema).toBeTruthy();
		const contUi =
			(uiSchema!.continuesContainerId as
				| {
						'ui:components'?: { stringField?: string };
						'ui:widget'?: unknown;
				  }
				| undefined) ?? {};
		expect(contUi['ui:components']?.stringField).toBe('hiddenField');
		expect(contUi).not.toHaveProperty('ui:widget');
		const priorBinUi =
			(uiSchema!.priorBinWeight as
				| { 'ui:components'?: { numberField?: string } }
				| undefined) ?? {};
		expect(priorBinUi['ui:components']?.numberField).toBe('hiddenField');
		const themeSrc = readFileSync(join(import.meta.dirname, 'form-theme.ts'), 'utf8');
		expect(themeSrc).toContain('hiddenField: HiddenField');
	});
});

describe('register leaf Ajv', () => {
	const leaf = substepConfig(loadFeragameConfig(feragameConfigYaml).jobs.intake, 'register');
	const schema = (leaf?.schema ?? null) as Schema | null;
	const uiSchema = (leaf?.uiSchema ?? null) as Record<string, unknown> | null;
	const validator = createAjvFormValidator<Record<string, unknown>>();

	const base = {
		client: 'CO',
		wasteCode: '160214',
		numeroFir: 'FIR-1',
		palletCount: 2,
		notes: ''
	};

	test('exclusiveMaximum vs truckWeightBeforeNumber rejects ≥ prior', () => {
		expect(schema).toBeTruthy();
		const props = (schema as { properties?: Record<string, unknown> }).properties ?? {};
		const after = props.truckWeightAfter as { exclusiveMaximum?: unknown } | undefined;
		expect(after?.exclusiveMaximum).toEqual({ $data: '1/truckWeightBeforeNumber' });
		expect(props).toHaveProperty('truckWeightBeforeNumber');

		const beforeUi =
			(uiSchema!.truckWeightBeforeNumber as
				| { 'ui:components'?: { numberField?: string } }
				| undefined) ?? {};
		expect(beforeUi['ui:components']?.numberField).toBe('hiddenField');

		expect(
			validator.isValid(schema!, schema!, {
				...base,
				truckWeightAfter: 1000,
				truckWeightBeforeNumber: 1000
			})
		).toBe(false);
		expect(
			validator.isValid(schema!, schema!, {
				...base,
				truckWeightAfter: 1001,
				truckWeightBeforeNumber: 1000
			})
		).toBe(false);
		expect(
			validator.isValid(schema!, schema!, {
				...base,
				truckWeightAfter: 900,
				truckWeightBeforeNumber: 1000
			})
		).toBe(true);
	});
});

describe('weigh leaf Ajv', () => {
	const leaf = substepConfig(loadFeragameConfig(feragameConfigYaml).jobs.lot_processing, 'weigh');
	const schema = (leaf?.schema ?? null) as Schema | null;
	const uiSchema = (leaf?.uiSchema ?? null) as Record<string, unknown> | null;
	const validator = createAjvFormValidator<Record<string, unknown>>();

	const base = {
		palletId: 'L1.1',
		averagePanelWeight: 20,
		weight: 415,
		idoneita: 'NIR',
		resolvedTareWeight: 25
	};

	test('tareKind=custom gates customTareWeight via dependencies oneOf', () => {
		expect(schema).toBeTruthy();
		const props = (schema as { properties?: Record<string, unknown> }).properties ?? {};
		expect(props).toHaveProperty('tareKind');
		expect(props).toHaveProperty('resolvedTareWeight');
		expect(props).not.toHaveProperty('customTareWeight');
		const weight = props.weight as { exclusiveMinimum?: unknown } | undefined;
		expect(weight?.exclusiveMinimum).toEqual({ $data: '1/resolvedTareWeight' });

		const deps = (schema as { dependencies?: Record<string, unknown> }).dependencies ?? {};
		const tareDep = deps.tareKind as { oneOf?: unknown[] } | undefined;
		expect(tareDep?.oneOf).toHaveLength(2);

		const resolvedUi =
			(uiSchema!.resolvedTareWeight as
				| { 'ui:components'?: { numberField?: string } }
				| undefined) ?? {};
		expect(resolvedUi['ui:components']?.numberField).toBe('hiddenField');

		expect(validator.isValid(schema!, schema!, { ...base, tareKind: 'industrial' })).toBe(true);
		expect(validator.isValid(schema!, schema!, { ...base, tareKind: 'custom' })).toBe(false);
		expect(
			validator.isValid(schema!, schema!, {
				...base,
				tareKind: 'custom',
				customTareWeight: 15,
				resolvedTareWeight: 15
			})
		).toBe(true);
	});

	test('exclusiveMinimum vs resolvedTareWeight rejects ≤ tare', () => {
		expect(
			validator.isValid(schema!, schema!, {
				...base,
				tareKind: 'industrial',
				weight: 25,
				resolvedTareWeight: 25
			})
		).toBe(false);
		expect(
			validator.isValid(schema!, schema!, {
				...base,
				tareKind: 'industrial',
				weight: 24,
				resolvedTareWeight: 25
			})
		).toBe(false);
		expect(
			validator.isValid(schema!, schema!, {
				...base,
				tareKind: 'industrial',
				weight: 26,
				resolvedTareWeight: 25
			})
		).toBe(true);
	});

	test('customTareWeight exclusiveMaximum vs weight rejects ≥ gross', () => {
		expect(
			validator.isValid(schema!, schema!, {
				...base,
				tareKind: 'custom',
				weight: 100,
				customTareWeight: 100,
				resolvedTareWeight: 100
			})
		).toBe(false);
		expect(
			validator.isValid(schema!, schema!, {
				...base,
				tareKind: 'custom',
				weight: 100,
				customTareWeight: 101,
				resolvedTareWeight: 101
			})
		).toBe(false);
		expect(
			validator.isValid(schema!, schema!, {
				...base,
				tareKind: 'custom',
				weight: 100,
				customTareWeight: 15,
				resolvedTareWeight: 15
			})
		).toBe(true);
	});
});

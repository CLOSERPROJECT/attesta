import { describe, expect, test } from 'vitest';

import * as m from '#lib/paraglide/messages.js';

import { displayFromChromeDisplayBag } from './live-task-chrome.svelte.js';
import {
	bundleMatches,
	chromeDisplayFromBundleBindings,
	domainFromBundleBindings,
	findTaskFormBundle,
	numberingFromBundle,
	planFromTaskFormBundle,
	sameTaskForm,
	todayFromBundleBindings,
	type TaskFormBundle
} from './task-form-bundle.js';

function sampleBundle(overrides: Partial<TaskFormBundle> = {}): TaskFormBundle {
	return {
		jobId: 'intake',
		taskId: 'codiceFir',
		jobInstanceId: 'NIR-1',
		title: 'Codice FIR',
		surface: 'live',
		schema: {
			type: 'object',
			properties: { codiceFir: { type: 'string' } }
		},
		uiSchema: { 'ui:options': { order: ['codiceFir'], hideTitle: true } },
		initialData: {},
		chrome: [],
		chromeFieldIds: [],
		sealFieldIds: ['codiceFir'],
		bindings: {
			domain: { lot: {}, pallet: {}, container: {} },
			instance: { id: 'NIR-1', label: 'NIR-1' }
		},
		...overrides
	};
}

describe('task-form-bundle scope', () => {
	test('hides the scope field and keys the projection on it', () => {
		const bundle = sampleBundle({
			schema: {
				type: 'object',
				properties: { material: { type: 'string', enum: ['glass', 'paper'] } }
			},
			scope: { field: 'material', options: [{ key: 'glass', label: 'Glass' }] }
		});
		const plan = planFromTaskFormBundle(bundle);
		expect(plan.schemas.uiSchema).toMatchObject({
			material: { 'ui:components': { stringField: 'hiddenField', enumField: 'hiddenField' } }
		});
		expect(plan.projectionKey).toContain('#scope:material');
		expect(planFromTaskFormBundle(sampleBundle()).projectionKey).not.toContain('#scope');
	});
});

describe('task-form-bundle', () => {
	test('bundleMatches requires job/task/instance', () => {
		const bundle = sampleBundle();
		expect(bundleMatches(bundle, 'intake', 'codiceFir', 'NIR-1')).toBe(true);
		expect(bundleMatches(bundle, 'intake', 'codiceFir', 'other')).toBe(false);
		expect(bundleMatches(null, 'intake', 'codiceFir', 'NIR-1')).toBe(false);
	});

	test('findTaskFormBundle selects by address including provisional empty id', () => {
		const bundles = [sampleBundle({ taskId: 'register', jobInstanceId: '' }), sampleBundle()];
		expect(findTaskFormBundle(bundles, 'intake', 'register', '')?.taskId).toBe('register');
		expect(findTaskFormBundle(bundles, 'intake', 'codiceFir', 'NIR-1')?.taskId).toBe('codiceFir');
		expect(findTaskFormBundle(bundles, 'intake', 'codiceFir', '')).toBeNull();
		expect(findTaskFormBundle([], 'intake', 'register', '')).toBeNull();
	});

	test('numberingFromBundle reads server-peeked $next values', () => {
		const numbering = { lot: 3 };
		expect(numberingFromBundle(sampleBundle({ numbering }))).toEqual(numbering);
		expect(numberingFromBundle(sampleBundle())).toBeUndefined();
		// Key present empty ≠ omitted: never invent unbound from `{}`.
		expect(numberingFromBundle(sampleBundle({ numbering: {} }))).toEqual({});
	});

	test('todayFromBundleBindings reads the server plant day', () => {
		expect(todayFromBundleBindings({ today: '2026-11-03' })).toBe('2026-11-03');
		expect(todayFromBundleBindings({})).toBeUndefined();
		expect(todayFromBundleBindings({ today: '' })).toBeUndefined();
		expect(todayFromBundleBindings({ today: 20261103 })).toBeUndefined();
	});

	test('planFromTaskFormBundle skips authored compile; chrome strip is Go prep', () => {
		const bundle = sampleBundle({
			chrome: [
				{
					id: 'hint',
					kind: 'readonly',
					expr: '1'
				}
			],
			chromeFieldIds: ['hint']
		});
		const plan = planFromTaskFormBundle(bundle);
		expect(plan.surface).toBe('live');
		expect(plan.schemas.schema).toBe(bundle.schema);
		expect(plan.chromeFieldIds).toEqual(['hint']);
		expect(plan.sealSubmission({ codiceFir: 'FIR-1', hint: 'x' })).toEqual({
			codiceFir: 'FIR-1',
			hint: 'x'
		});
	});

	test('planFromTaskFormBundle locks seeded fields and adds chrome paint without seal strip', () => {
		const bundle = sampleBundle({
			schema: {
				type: 'object',
				properties: { lotId: { type: 'string' }, note: { type: 'string' } }
			},
			uiSchema: {
				lotId: { 'ui:components': { stringField: 'enumField' } },
				note: { 'ui:components': { stringField: 'enumField' } }
			} as TaskFormBundle['uiSchema'],
			projectionKey: 'startLot-v1',
			chromeFieldIds: []
		});
		const plan = planFromTaskFormBundle(bundle, { seededFields: ['lotId'] });
		const uiSchema = plan.schemas.uiSchema as TaskFormBundle['uiSchema'] & Record<string, unknown>;
		expect(uiSchema.lotId).toMatchObject({
			'ui:components': {
				stringField: 'readonlyField',
				enumField: 'readonlyField'
			},
			'ui:options': { chromeId: 'lotId' }
		});
		expect(uiSchema.note).toEqual({
			'ui:components': { stringField: 'enumField' }
		});
		expect(plan.chrome).toContainEqual({
			id: 'lotId',
			kind: 'readonly',
			expr: '$.lotId'
		});
		expect(plan.chromeFieldIds).toEqual([]);
		expect(plan.projectionKey).toBe('startLot-v1#seed:lotId');
	});

	test('dataReport chrome paints bindings.chromeDisplay without Domain walk', () => {
		const bundle = sampleBundle({
			jobId: 'line',
			taskId: 'loadedExtracted',
			jobInstanceId: '1st',
			chrome: [{ id: 'resultsReport', kind: 'dataReport', title: 'Risultati finali' }],
			chromeFieldIds: ['resultsReport'],
			bindings: {
				domain: {
					lot: {},
					pallet: {},
					container: {}
				},
				chromeDisplay: {
					resultsReport: {
						value: null,
						error: null,
						title: 'Risultati finali',
						sections: [
							{
								id: 'L1',
								secondaryIds: ['L2'],
								rows: [
									{
										label: 'Camion lordo',
										value: '1000',
										error: null,
										tone: null
									},
									{
										label: 'Pannelli vs estratto',
										value: '70 kg (60%)',
										error: null,
										tone: 'danger'
									}
								]
							}
						]
					}
				},
				instance: { id: '1st' }
			}
		});

		expect(domainFromBundleBindings(bundle.bindings)).toEqual({
			lot: {},
			pallet: {},
			container: {}
		});

		const bag = chromeDisplayFromBundleBindings(bundle.bindings);
		const display = displayFromChromeDisplayBag(bag, {
			id: 'resultsReport',
			kind: 'dataReport',
			title: 'Risultati finali'
		});
		expect(display.error).toBeNull();
		expect(display.title).toBe('Risultati finali');
		expect(display.sections).toEqual([
			{
				id: 'L1',
				secondaryIds: ['L2'],
				rows: [
					{ label: 'Camion lordo', value: '1000', error: null, tone: null },
					{
						label: 'Pannelli vs estratto',
						value: '70 kg (60%)',
						error: null,
						tone: 'danger'
					}
				]
			}
		]);
	});

	test('measures chrome maps into the plan unchanged and paints from the bag', () => {
		const bundle = sampleBundle({
			jobId: 'lot_processing',
			taskId: 'closeLot',
			jobInstanceId: 'L1',
			chrome: [{ id: 'lotSummary', kind: 'measures', title: 'Riepilogo lotto' }],
			chromeFieldIds: ['lotSummary'],
			bindings: {
				domain: {},
				chromeDisplay: {
					lotSummary: {
						value: null,
						error: null,
						title: 'Riepilogo lotto',
						rows: [{ label: 'Netto', value: '200 kg', error: null, tone: null }]
					}
				},
				instance: { id: 'L1' }
			}
		});
		const plan = planFromTaskFormBundle(bundle);
		expect(plan.chrome).toEqual([{ id: 'lotSummary', kind: 'measures', title: 'Riepilogo lotto' }]);
		const entry = plan.chrome[0];
		if (entry.kind === 'readonly') throw new Error('expected a server display entry');
		const display = displayFromChromeDisplayBag(
			chromeDisplayFromBundleBindings(bundle.bindings),
			entry
		);
		expect(display.rows).toEqual([{ label: 'Netto', value: '200 kg', error: null, tone: null }]);
	});

	test('missing chromeDisplay entry yields chrome-display-missing', () => {
		const display = displayFromChromeDisplayBag(undefined, {
			id: 'resultsReport',
			kind: 'dataReport',
			title: 'Risultati finali'
		});
		expect(display.error).toBe(m.chrome_display_missing());
		expect(display.title).toBe('Risultati finali');
		expect(display.sections).toEqual([]);
	});

	test('dataReport flat rows chrome paints without sections / section id', () => {
		const bundle = sampleBundle({
			jobId: 'line',
			taskId: 'weightCheck',
			jobInstanceId: 'NIR-1',
			chrome: [{ id: 'registeredData', kind: 'dataReport', title: 'Dati registrati' }],
			chromeFieldIds: ['registeredData'],
			bindings: {
				domain: {
					lot: {},
					pallet: {},
					container: {}
				},
				chromeDisplay: {
					registeredData: {
						value: null,
						error: null,
						title: 'Dati registrati',
						rows: [
							{
								label: 'Peso camion live',
								value: '1200',
								error: null,
								tone: null
							},
							{
								label: 'Somma pesi bancali live',
								value: '1180',
								error: null,
								tone: null
							},
							{
								label: 'Match %',
								value: '98.33333333333333',
								error: null,
								tone: 'green'
							}
						]
					}
				},
				instance: { id: 'NIR-1' }
			}
		});

		const bag = chromeDisplayFromBundleBindings(bundle.bindings);
		const display = displayFromChromeDisplayBag(bag, {
			id: 'registeredData',
			kind: 'dataReport',
			title: 'Dati registrati'
		});
		expect(display.error).toBeNull();
		expect(display.title).toBe('Dati registrati');
		expect(display.sections).toEqual([]);
		expect(display.rows).toEqual([
			{ label: 'Peso camion live', value: '1200', error: null, tone: null },
			{ label: 'Somma pesi bancali live', value: '1180', error: null, tone: null },
			{ label: 'Match %', value: '98.33333333333333', error: null, tone: 'green' }
		]);
	});
});

describe('sameTaskForm', () => {
	const bound = (lot: unknown, truck: unknown = {}) => ({
		domain: { lot, truck },
		instance: { id: 'NIR-1' }
	});
	const readsLot = {
		derived: { peer: { expr: '$lookup($domain.lot, $instance.id).weight' } }
	};

	test('a write elsewhere in the plant is not a difference', () => {
		expect(
			sameTaskForm(
				sampleBundle({ bindings: bound({ A: {} }), numbering: { pallet: 4 } }),
				sampleBundle({ bindings: bound({ A: {}, B: {} }), numbering: { pallet: 5 } })
			)
		).toBe(true);
	});

	test('a change in the roles offered keeps the form as it is', () => {
		expect(
			sameTaskForm(
				sampleBundle(),
				sampleBundle({
					actingRoles: [
						{ slug: 'ins', name: 'Inspector' },
						{ slug: 'op', name: 'Operator' }
					]
				})
			)
		).toBe(true);
	});

	test('compares forms without chrome, which the server sends as null', () => {
		const chrome = null as unknown as TaskFormBundle['chrome'];
		expect(sameTaskForm(sampleBundle({ chrome }), sampleBundle({ chrome }))).toBe(true);
	});

	test('only the kinds the form reads count', () => {
		const a = sampleBundle({ ...readsLot, bindings: bound({ A: {} }) });
		expect(
			sameTaskForm(a, sampleBundle({ ...readsLot, bindings: bound({ A: {} }, { T: {} }) }))
		).toBe(true);
		expect(
			sameTaskForm(a, sampleBundle({ ...readsLot, bindings: bound({ A: { weight: 1 } }) }))
		).toBe(false);
	});

	test('an expression that takes the whole Domain compares all of it', () => {
		const whole = {
			chrome: [{ id: 'n', kind: 'readonly' as const, expr: '$count($keys($domain))' }]
		};
		expect(
			sameTaskForm(
				sampleBundle({ ...whole, bindings: bound({}) }),
				sampleBundle({ ...whole, bindings: bound({}, { T: {} }) })
			)
		).toBe(false);
	});

	test.each([
		{ schema: { type: 'object' as const } },
		{ initialData: { codiceFir: 'X' } },
		{ bindings: { domain: {}, chromeDisplay: { check: { value: '2' } } } }
	])('rows, prefill and painted figures count', (over) => {
		expect(
			sameTaskForm(
				sampleBundle({ bindings: { domain: {} } }),
				sampleBundle({ bindings: { domain: {} }, ...over })
			)
		).toBe(false);
	});
});

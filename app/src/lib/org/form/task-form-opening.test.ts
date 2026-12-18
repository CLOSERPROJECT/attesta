import { describe, expect, test } from 'vitest';

import type { DraftEntry, ResolvedDraftAddress } from '../drafts.js';
import type { TaskFormBundle } from './task-form-bundle.js';
import { openTaskForm, taskFormOpeningKey } from './task-form-opening.js';

function bundle(overrides: Partial<TaskFormBundle> = {}): TaskFormBundle {
	return {
		jobId: 'intake',
		taskId: 'register',
		jobInstanceId: '',
		title: 'Register',
		surface: 'live',
		schema: {
			type: 'object',
			properties: {
				lotId: { type: 'string' },
				material: { type: 'string', enum: ['glass', 'paper'] },
				weight: { type: 'number' },
				notes: { type: 'string' }
			}
		},
		uiSchema: {},
		initialData: { weight: 0, notes: 'n/a' },
		chrome: [],
		chromeFieldIds: [],
		sealFieldIds: [],
		bindings: {},
		...overrides
	};
}

const scoped = (o: Partial<TaskFormBundle> = {}) =>
	bundle({ scope: { field: 'material', options: [{ key: 'glass', label: 'Glass' }] }, ...o });

function address(
	seed: Record<string, string> = {},
	draftBagInstanceKey = ''
): ResolvedDraftAddress {
	return { taskPath: 'intake/register', draftBagInstanceKey, seed };
}

function uiComponent(plan: ReturnType<typeof openTaskForm>['plan'], field: string): unknown {
	const node = (plan.schemas.uiSchema as Record<string, Record<string, unknown> | undefined>)[
		field
	];
	return (node?.['ui:components'] as Record<string, unknown> | undefined)?.stringField;
}

describe('openTaskForm', () => {
	test('fresh open writes initialData with no lock', () => {
		const opening = openTaskForm({
			bundle: bundle(),
			address: address(),
			scopeKey: '',
			prior: null
		});
		expect(opening.write).toEqual({ value: { weight: 0, notes: 'n/a' } });
		expect(opening.seededFields).toEqual([]);
		expect(uiComponent(opening.plan, 'lotId')).toBeUndefined();
	});

	test('fresh open with empty initialData writes nothing', () => {
		const opening = openTaskForm({
			bundle: bundle({ initialData: {} }),
			address: address(),
			scopeKey: '',
			prior: null
		});
		expect(opening.write).toBeNull();
	});

	test('URL-seeded open keeps initialData under the router-seeded bag and locks seed fields', () => {
		const seed = { lotId: 'L9' };
		const prior: DraftEntry = { value: { lotId: 'L9' }, dirty: false, seededFields: ['lotId'] };
		const opening = openTaskForm({
			bundle: bundle(),
			address: address(seed, 'seed:lotId=L9'),
			scopeKey: '',
			prior
		});
		expect(opening.write).toEqual({
			value: { weight: 0, notes: 'n/a', lotId: 'L9' },
			seededFields: ['lotId']
		});
		expect(opening.seededFields).toEqual(['lotId']);
		expect(uiComponent(opening.plan, 'lotId')).toBe('readonlyField');
	});

	test('Scope field is hidden and its key lands in the write before mount', () => {
		const opening = openTaskForm({
			bundle: scoped(),
			address: address(),
			scopeKey: 'glass',
			prior: null
		});
		expect(opening.write?.value).toEqual({ weight: 0, notes: 'n/a', material: 'glass' });
		expect(uiComponent(opening.plan, 'material')).toBe('hiddenField');
	});

	test('Scope change rewrites the key, keeps dirty values, and changes the opening key', () => {
		const prior: DraftEntry = { value: { material: 'glass', weight: 12 }, dirty: true };
		const opening = openTaskForm({
			bundle: scoped(),
			address: address(),
			scopeKey: 'paper',
			prior
		});
		expect(opening.write?.value).toEqual({ material: 'paper', weight: 12 });
		expect(taskFormOpeningKey(address(), 'paper')).not.toBe(taskFormOpeningKey(address(), 'glass'));
	});

	test('Scope wins over a URL seed on the same field and drops its lock', () => {
		const opening = openTaskForm({
			bundle: scoped(),
			address: address({ material: 'paper', lotId: 'L1' }, 'seed:x'),
			scopeKey: 'glass',
			prior: null
		});
		expect(opening.write?.value).toMatchObject({ material: 'glass', lotId: 'L1' });
		expect(opening.seededFields).toEqual(['lotId']);
		expect(opening.write?.seededFields).toEqual(['lotId']);
		expect(uiComponent(opening.plan, 'material')).toBe('hiddenField');
	});

	test('projection seed scope stays server-side: only the address seed reaches the value', () => {
		const opening = openTaskForm({
			bundle: scoped({ projectionSeedScopeId: 'L9' }),
			address: address(),
			scopeKey: 'glass',
			prior: null
		});
		expect(opening.write).toEqual({ value: { weight: 0, notes: 'n/a', material: 'glass' } });
		expect(opening.seededFields).toEqual([]);
	});

	test('cleared Draft after Commit re-seeds from initialData and Scope', () => {
		const opening = openTaskForm({
			bundle: scoped(),
			address: address(),
			scopeKey: 'glass',
			prior: null
		});
		expect(opening.write).toEqual({ value: { weight: 0, notes: 'n/a', material: 'glass' } });
	});

	test('dirty prior replaces initialData (cleared fields do not resurrect)', () => {
		const prior: DraftEntry = { value: { weight: 5 }, dirty: true };
		const opening = openTaskForm({ bundle: bundle(), address: address(), scopeKey: '', prior });
		expect(opening.write).toBeNull();
	});

	test('seed wins over dirty values for its keys', () => {
		const prior: DraftEntry = { value: { lotId: 'old', weight: 5 }, dirty: true };
		const opening = openTaskForm({
			bundle: bundle(),
			address: address({ lotId: 'L2' }, 'L1'),
			scopeKey: '',
			prior
		});
		expect(opening.write?.value).toEqual({ lotId: 'L2', weight: 5 });
	});

	test('existing instance uses the bag provenance when the seed is empty', () => {
		const prior: DraftEntry = {
			value: { weight: 0, notes: 'n/a', lotId: 'L9' },
			dirty: false,
			seededFields: ['lotId']
		};
		const opening = openTaskForm({
			bundle: bundle(),
			address: address({}, 'L9'),
			scopeKey: '',
			prior
		});
		expect(opening.write).toBeNull();
		expect(opening.seededFields).toEqual(['lotId']);
		expect(uiComponent(opening.plan, 'lotId')).toBe('readonlyField');
	});
});

describe('taskFormOpeningKey', () => {
	test('differs across bag key, seed fields and scope', () => {
		const base = taskFormOpeningKey(address({}, ''), '');
		expect(taskFormOpeningKey(address({}, 'L1'), '')).not.toBe(base);
		expect(taskFormOpeningKey(address({ lotId: 'L1' }, ''), '')).not.toBe(base);
		expect(taskFormOpeningKey(address({}, ''), 'glass')).not.toBe(base);
		expect(taskFormOpeningKey(address({ b: '1', a: '2' }), '')).toBe(
			taskFormOpeningKey(address({ a: '3', b: '4' }), '')
		);
	});
});

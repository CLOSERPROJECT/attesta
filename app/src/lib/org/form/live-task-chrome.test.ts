import { describe, expect, test } from 'vitest';

import { parse as parseYaml } from 'yaml';

import feragameConfigYaml from '$org-fixtures/feragame-config.yaml?raw';

import * as m from '#lib/paraglide/messages.js';

import {
	evaluateChromeEntry,
	formatChromeEvalValue,
	previewNextNumbers
} from './live-task-chrome.svelte.js';
import { loadFeragameConfig, taskConfig } from './load-feragame-config.js';
import { operatorFromLoad } from './operator-identity.js';

describe('formatChromeEvalValue', () => {
	test('undefined → chrome-failed', () => {
		expect(formatChromeEvalValue(undefined)).toEqual({
			value: null,
			error: m.chrome_failed()
		});
	});

	test('string value paints', () => {
		expect(formatChromeEvalValue('Ada')).toEqual({ value: 'Ada', error: null });
	});
});

describe('evaluateChromeEntry $operator', () => {
	test('with getOperator displayName resolves $operator.displayName', async () => {
		const operator = operatorFromLoad({
			org: 'feragame',
			userId: 'u1',
			displayName: 'Ada',
			roles: ['administration']
		});
		const got = await evaluateChromeEntry('$operator.displayName', {}, {}, undefined, operator);
		expect(got).toEqual({ value: 'Ada', error: null });
	});

	test('without operator → chrome-failed', async () => {
		const got = await evaluateChromeEntry('$operator.displayName', {}, {}, undefined);
		expect(got).toEqual({ value: null, error: m.chrome_failed() });
	});
});

describe('evaluateChromeEntry $today', () => {
	test('binds the plant day it is given', async () => {
		const got = await evaluateChromeEntry(
			'$today',
			{},
			{},
			undefined,
			undefined,
			undefined,
			'2026-11-03'
		);
		expect(got).toEqual({ value: '2026-11-03', error: null });
	});

	test('without a plant day $today stays unbound → chrome-failed, never a local guess', async () => {
		const got = await evaluateChromeEntry('$today', {}, {}, undefined);
		expect(got).toEqual({ value: null, error: m.chrome_failed() });
	});

	test('progressive-style dateStamp uses $today', async () => {
		const got = await evaluateChromeEntry(
			"$substring($replace($today, '-', ''), 2)",
			{},
			{},
			undefined,
			undefined,
			undefined,
			'2026-11-03'
		);
		expect(got).toEqual({ value: '261103', error: null });
	});
});

describe('feragame intake.register truckWeightBefore chrome', () => {
	const register = taskConfig(loadFeragameConfig(feragameConfigYaml).jobs.intake, 'register')!;
	const chrome = register.chrome as Record<string, { kind?: string; expr?: string }>;
	const expr = chrome.truckWeightBefore?.expr ?? '';

	test('fixture authors truckWeightBefore readonly expr', () => {
		expect(chrome.truckWeightBefore?.kind).toBe('readonly');
		expect(expr.length).toBeGreaterThan(0);
	});

	/** BootPreview: EmptyDomain + stub/no subject — must not surface chrome-failed. */
	test('BootPreview empty domain paints without chrome-failed', async () => {
		const got = await evaluateChromeEntry(expr, {}, { truck: {}, lot: {} }, { id: 'new' });
		expect(got.error).toBeNull();
		expect(got.value).toBeNull();
	});

	test('live truck lastScaleReading still paints', async () => {
		const got = await evaluateChromeEntry(
			expr,
			{},
			{ truck: { T1: { lastScaleReading: 1200 } } },
			{ id: 'T1' }
		);
		expect(got).toEqual({ value: '1200', error: null });
	});
});

/** Paint-ready wire from ChromeForBootPreview — SPA eval stays dumb (no preview mode). */
describe('BootPreview paint-ready chrome wire', () => {
	/** Stale Mongo Active Config still serves bare lookup; server returns literal `null`. */
	test('literal null paints empty without chrome-failed', async () => {
		const got = await evaluateChromeEntry('null', {}, { truck: {} }, { id: 'new' });
		expect(got).toEqual({ value: null, error: null });
	});

	test('bare lookup still chrome-failed client-side (server must paint-ready)', async () => {
		const got = await evaluateChromeEntry(
			'$lookup($domain.truck, $instance.id).lastScaleReading',
			{},
			{ truck: {} },
			{ id: 'new' }
		);
		expect(got).toEqual({ value: null, error: m.chrome_failed() });
	});

	/** Server materializes `$operator.displayName` — SPA BootPreview has no OrgSession Load. */
	test('materialized operator literal paints without getOperator', async () => {
		const got = await evaluateChromeEntry('"Ada"', {}, {}, undefined);
		expect(got).toEqual({ value: 'Ada', error: null });
	});
});

describe('operatorFromLoad', () => {
	test('maps Load viewer fields', () => {
		expect(
			operatorFromLoad({
				org: 'feragame',
				userId: 'u1',
				displayName: 'Ada',
				roles: ['administration']
			})
		).toEqual({
			userId: 'u1',
			displayName: 'Ada',
			org: 'feragame',
			roles: ['administration']
		});
	});

	test('null Load → undefined', () => {
		expect(operatorFromLoad(null)).toBeUndefined();
	});
});

describe('$next.<kind> preview', () => {
	const doc = parseYaml(feragameConfigYaml) as {
		domain: { entities: { lot: { number: { bucket: string } } } };
	};
	const bucket = doc.domain.entities.lot.number.bucket;
	const numbering = { lot: { bucket, last: { 'CO/2026-10-29': 2, 'SU/2026-10-29': 7 } } };
	const register = taskConfig(loadFeragameConfig(feragameConfigYaml).jobs.intake, 'register')!;
	const chrome = register.chrome as Record<string, { expr?: string }>;

	test('fixture previews the lot number with $next.lot', () => {
		expect(chrome.progressiveNumber?.expr).toBe('$next.lot');
	});

	test('the draft client picks the bucket: CO continues, an unseen client starts at 1', async () => {
		expect(await previewNextNumbers(numbering, { client: 'CO' }, '2026-10-29')).toEqual({ lot: 3 });
		expect(await previewNextNumbers(numbering, { client: 'DA' }, '2026-10-29')).toEqual({ lot: 1 });
	});

	test('a new day restarts every client bucket', async () => {
		expect(await previewNextNumbers(numbering, { client: 'CO' }, '2026-10-30')).toEqual({ lot: 1 });
	});

	test('a kind without a bucket previews from the empty-bucket counter', async () => {
		expect(await previewNextNumbers({ container: { last: { '': 4 } } }, {}, '2026-10-29')).toEqual({
			container: 5
		});
		expect(await previewNextNumbers({ container: { last: {} } }, {}, '2026-10-29')).toEqual({
			container: 1
		});
	});

	test('a bucket that does not evaluate previews nothing for the kind', async () => {
		const got = await previewNextNumbers(
			{ lot: { bucket: 'client', last: {} }, truck: { last: { '': 1 } } },
			{},
			'2026-10-29'
		);
		expect(got).toEqual({ truck: 2 });
	});

	test('without a plant day or numbering $next stays unbound', async () => {
		expect(await previewNextNumbers(numbering, { client: 'CO' }, undefined)).toBeUndefined();
		expect(await previewNextNumbers(undefined, { client: 'CO' }, '2026-10-29')).toBeUndefined();
	});

	test('chrome reads the preview through $next', async () => {
		const got = await evaluateChromeEntry(
			'$next.lot',
			{ client: 'CO' },
			{},
			undefined,
			undefined,
			undefined,
			'2026-10-29',
			{ lot: 3 }
		);
		expect(got).toEqual({ value: '3', error: null });
		const unbound = await evaluateChromeEntry('$next.lot', {}, {}, undefined);
		expect(unbound).toEqual({ value: null, error: m.chrome_failed() });
	});
});

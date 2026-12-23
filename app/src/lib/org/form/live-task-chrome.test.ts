import { describe, expect, test } from 'vitest';

import feragameConfigYaml from '$org-fixtures/feragame-config.yaml?raw';

import * as m from '#lib/paraglide/messages.js';
import { overwriteGetLocale } from '#lib/paraglide/runtime.js';

import { forChrome, settleLiveNumberingPeek, transitionLiveNumbering } from './live-numbering.js';
import {
	evaluateChromeEntry,
	displayFromChromeDisplayBag,
	formatChromeEvalValue,
	startLiveTaskChrome
} from './live-task-chrome.svelte.js';
import type { ChromeServerDisplay, TaskFormPlan } from './task-form-plan.js';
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

describe('a form value that cannot be shown', () => {
	test.each(['en', 'it'] as const)(
		'a failed numbering request reads as a sentence, not a code (%s)',
		async (locale) => {
			overwriteGetLocale(() => locale);
			const got = await evaluateChromeEntry(
				'$next.lot',
				{},
				{},
				undefined,
				undefined,
				undefined,
				undefined,
				forChrome(settleLiveNumberingPeek(undefined))
			);
			for (const text of [got.error, m.chrome_display_missing()]) {
				expect(text).toMatch(/^\p{Lu}.+ .+\.$/u);
				expect(text).not.toMatch(/chrome/i);
			}
		}
	);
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

	test('live truckWeightBeforeNumber peer still paints', async () => {
		// Chrome reads the derived draft peer (not Domain lastScaleReading directly).
		const got = await evaluateChromeEntry(
			expr,
			{ truckWeightBeforeNumber: 1200 },
			{ truck: { T1: { lastScaleReading: 1200 } } },
			{ id: 'T1' }
		);
		expect(got).toEqual({ value: '1200', error: null });
	});

	test('empty peer paints null (hideIfNull omits readonly chrome)', async () => {
		const got = await evaluateChromeEntry(
			expr,
			{},
			{ truck: { T1: { lastScaleReading: 1200 } } },
			{ id: 'T1' }
		);
		expect(got).toEqual({ value: null, error: null });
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
	const register = taskConfig(loadFeragameConfig(feragameConfigYaml).jobs.intake, 'register')!;
	const chrome = register.chrome as Record<string, { expr?: string }>;

	test('fixture previews the lot number with $next.lot', () => {
		expect(chrome.progressiveNumber?.expr).toBe('$next.lot');
	});

	test('chrome binds server-peeked $next without client bucket eval', async () => {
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

	test('pending hold map still paints $next (no chrome-failed mid-flight)', async () => {
		const baseline = { lot: 3 };
		const { state } = transitionLiveNumbering(
			baseline,
			{ client: 'XX' },
			{ client: 'CO' },
			{ kind: 'seed', map: baseline }
		);
		expect(state.kind).toBe('pending');
		const hold = forChrome(state);
		expect(hold).toEqual(baseline);
		const got = await evaluateChromeEntry(
			'$next.lot',
			{ client: 'XX' },
			{},
			undefined,
			undefined,
			undefined,
			'2026-10-29',
			hold
		);
		expect(got).toEqual({ value: '3', error: null });
	});
});

describe('files in chrome', () => {
	const file = { fileId: 'f1', name: 'a.pdf', type: '', size: 2048, sha256: 'ab' };

	test('an expression and a report row print them by name', () => {
		expect(formatChromeEvalValue([file]).value).toBe('a.pdf (2 KB)');
		const rows = [{ label: 'Photo', value: file }];
		const shown = displayFromChromeDisplayBag({ passportSnapshot: { rows } }, {
			id: 'passportSnapshot',
			kind: 'dataReport'
		} as ChromeServerDisplay);
		expect(shown.rows?.[0].value).toBe('a.pdf (2 KB)');
	});
});

describe('startLiveTaskChrome measures', () => {
	test('a measures entry paints from the server bag, not from an expression', async () => {
		const plan = {
			surface: 'live',
			schemas: { schema: { type: 'object', properties: {} }, uiSchema: {} },
			chrome: [{ id: 'lotSummary', kind: 'measures', title: 'Riepilogo lotto' }],
			chromeFieldIds: ['lotSummary'],
			projectionKey: 'k',
			sealSubmission: (value: Record<string, unknown>) => value
		} as unknown as TaskFormPlan;
		const row = { label: 'Netto', value: '4.850,5 kg', error: null, tone: null };
		const handle = startLiveTaskChrome(() => plan, {
			getValue: () => ({}),
			setValue: () => {},
			seedValue: () => {},
			getDomain: () => ({}),
			getChromeDisplayBag: () => ({ lotSummary: { title: 'Riepilogo lotto', rows: [row] } })
		});
		await handle.whenSettled();
		expect(handle.chromeDisplay('lotSummary').rows).toEqual([row]);
		handle.dispose();
	});
});

describe('a preview row', () => {
	test.each(['en', 'it'] as const)('says yes or no as the Passport page does (%s)', (locale) => {
		overwriteGetLocale(() => locale);
		const got = displayFromChromeDisplayBag(
			{ p: { rows: [true, false].map((value) => ({ label: 'Checked', value })) } },
			{ id: 'p', kind: 'dataReport' }
		);
		expect(got.rows?.map((row) => row.value)).toEqual([m.recap_bool_yes(), m.recap_bool_no()]);
	});
});

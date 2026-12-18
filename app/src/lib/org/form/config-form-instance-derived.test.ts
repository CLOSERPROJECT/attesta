import { describe, expect, test } from 'vitest';
import type { Schema } from '@sjsf/form';

import { ConfigForm } from './config-form.svelte.js';
import { evaluateChromeEntry } from './live-task-chrome.svelte.js';
import { loadFeragameConfig, taskConfig } from './load-feragame-config.js';

import feragameConfigYaml from '$org-fixtures/feragame-config.yaml?raw';

/** Register bound peer uses `$lookup($domain.truck, $instance.id)` — must bind `$instance`. */
describe('ConfigForm derived $instance (register truckWeightBeforeNumber)', () => {
	const register = taskConfig(loadFeragameConfig(feragameConfigYaml).jobs.intake, 'register')!;
	const derived = register.derived as Record<string, { expr?: string }>;
	const chrome = register.chrome as Record<string, { kind?: string; expr?: string }>;
	const peerExpr = derived.truckWeightBeforeNumber?.expr ?? '';
	const chromeExpr = chrome.truckWeightBefore?.expr ?? '';

	test('fixture authors instance-scoped derived peer + peer-driven chrome', () => {
		expect(peerExpr).toContain('$instance.id');
		expect(peerExpr).toContain('lastScaleReading');
		expect(chrome.truckWeightBefore?.kind).toBe('readonly');
		expect(chromeExpr).toContain('truckWeightBeforeNumber');
	});

	test('without $instance peer stays empty (chrome would hideIfNull)', async () => {
		const form = new ConfigForm<Record<string, unknown>>({
			schema: {
				type: 'object',
				properties: { truckWeightBeforeNumber: { type: 'number' } }
			} as Schema,
			initialValue: {},
			derived: { truckWeightBeforeNumber: { expr: peerExpr } },
			getDomain: () => ({ truck: { T1: { lastScaleReading: 1200 } } })
		});
		await form.whenSettled();
		expect(form.value.truckWeightBeforeNumber).toBeUndefined();
	});

	test('with $instance peer paints and chrome readonly stays visible', async () => {
		const form = new ConfigForm<Record<string, unknown>>({
			schema: {
				type: 'object',
				properties: { truckWeightBeforeNumber: { type: 'number' } }
			} as Schema,
			initialValue: {},
			derived: { truckWeightBeforeNumber: { expr: peerExpr } },
			getDomain: () => ({ truck: { T1: { lastScaleReading: 1200 } } }),
			getInstance: () => ({ id: 'T1' })
		});
		await form.whenSettled();
		expect(form.value.truckWeightBeforeNumber).toBe(1200);

		const painted = await evaluateChromeEntry(
			chromeExpr,
			form.value as Record<string, unknown>,
			{ truck: { T1: { lastScaleReading: 1200 } } },
			{ id: 'T1' }
		);
		expect(painted).toEqual({ value: '1200', error: null });
	});
});

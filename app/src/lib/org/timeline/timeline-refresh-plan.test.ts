import { describe, expect, test } from 'vitest';

import { normalizeTaskAddress, taskAddressKey, type TaskAddress } from '../task-address.js';
import {
	planTimelineRefresh,
	type TimelineRefreshFacts,
	type OwnDomainChange
} from './timeline-refresh-plan.js';

function taskAddr(taskId = 'register'): TaskAddress {
	return normalizeTaskAddress({
		stream: 'pv-recovery',
		instance: '261102-1',
		jobId: 'intake',
		jobInstanceId: '261102-1',
		taskId
	});
}

function change(
	follow: OwnDomainChange['follow'],
	addr: TaskAddress,
	submitMany = false
): OwnDomainChange {
	return { origin: 'own', revision: 7, addr, follow, submitMany };
}

const viewable: TimelineRefreshFacts = { routeKind: 'instance', hasView: true };
const noViewInstance: TimelineRefreshFacts = { routeKind: 'instance', hasView: false };
const noViewBoot: TimelineRefreshFacts = { routeKind: 'boot', hasView: false };

describe('planTimelineRefresh', () => {
	test('stay submitMany schedules timeline and recap refresh', () => {
		// Form remount outcome is owned by TimelineSession tests; plan only decides schedule.
		const addr = taskAddr();
		const plan = planTimelineRefresh([change('stay', addr, true)], viewable);
		expect(plan.timeline).toBe(true);
		expect(plan.worklistOnly).toBe(false);
		expect(plan.recapRefresh).toEqual([addr]);
		expect(plan.revalidateRecaps).toBe(true);
		expect(plan.background).toBe(false);
	});

	test('stay without submitMany schedules timeline and recap refresh', () => {
		// Form-hold / no-remount outcome is owned by TimelineSession tests.
		const addr = taskAddr();
		const plan = planTimelineRefresh([change('stay', addr)], viewable);
		expect(plan.timeline).toBe(true);
		expect(plan.worklistOnly).toBe(false);
		expect(plan.recapRefresh).toEqual([addr]);
		expect(plan.revalidateRecaps).toBe(true);
		expect(plan.background).toBe(false);
	});

	test('advance with a view reloads the timeline on instance route', () => {
		const addr = taskAddr();
		const plan = planTimelineRefresh([change('advance', addr)], viewable);
		expect(plan.timeline).toBe(true);
		expect(plan.worklistOnly).toBe(false);
		expect(plan.formMode).toBe('revalidate');
		expect(plan.ownKeys).toEqual([taskAddressKey(addr)]);
		expect(plan.holdOpenForms).toBe(false);
		expect(plan.recapRefresh).toEqual([addr]);
		expect(plan.revalidateRecaps).toBe(true);
		expect(plan.background).toBe(false);
	});

	test('advance with a view reloads the timeline on boot route', () => {
		const addr = taskAddr();
		const plan = planTimelineRefresh([change('advance', addr)], {
			routeKind: 'boot',
			hasView: true
		});
		expect(plan.timeline).toBe(true);
		expect(plan.worklistOnly).toBe(false);
		expect(plan.formMode).toBe('revalidate');
		expect(plan.ownKeys).toEqual([taskAddressKey(addr)]);
		expect(plan.holdOpenForms).toBe(false);
		expect(plan.recapRefresh).toEqual([addr]);
		expect(plan.revalidateRecaps).toBe(true);
		expect(plan.background).toBe(false);
	});

	test('advance without a view hydrates the Worklist on instance route', () => {
		const addr = taskAddr();
		const plan = planTimelineRefresh([change('advance', addr)], noViewInstance);
		expect(plan.timeline).toBe(false);
		expect(plan.worklistOnly).toBe(true);
		expect(plan.recapRefresh).toEqual([addr]);
		expect(plan.revalidateRecaps).toBe(true);
		expect(plan.background).toBe(false);
	});

	test('advance without a view does nothing extra on boot route', () => {
		const addr = taskAddr();
		const plan = planTimelineRefresh([change('advance', addr)], noViewBoot);
		expect(plan.timeline).toBe(false);
		expect(plan.worklistOnly).toBe(false);
		expect(plan.recapRefresh).toEqual([addr]);
		expect(plan.revalidateRecaps).toBe(true);
		expect(plan.background).toBe(false);
	});

	test('leaving only refreshes the recap on instance route', () => {
		const addr = taskAddr();
		const plan = planTimelineRefresh([change('leaving', addr)], viewable);
		expect(plan.timeline).toBe(false);
		expect(plan.worklistOnly).toBe(false);
		expect(plan.recapRefresh).toEqual([addr]);
		expect(plan.revalidateRecaps).toBe(true);
		expect(plan.background).toBe(false);
	});

	test('leaving only refreshes the recap on boot route without a view', () => {
		const addr = taskAddr();
		const plan = planTimelineRefresh([change('leaving', addr)], noViewBoot);
		expect(plan.timeline).toBe(false);
		expect(plan.worklistOnly).toBe(false);
		expect(plan.recapRefresh).toEqual([addr]);
		expect(plan.revalidateRecaps).toBe(true);
		expect(plan.background).toBe(false);
	});

	test('two changes on the same address produce one recap refresh', () => {
		const addr = taskAddr();
		const plan = planTimelineRefresh([change('stay', addr), change('advance', addr)], viewable);
		expect(plan.recapRefresh).toHaveLength(1);
		expect(plan.recapRefresh[0]).toBe(addr);
	});

	test('stay plus leaving keeps the timeline reload and drops worklistOnly', () => {
		const stay = taskAddr('register');
		const leaving = taskAddr('seal');
		const plan = planTimelineRefresh(
			[change('leaving', leaving), change('stay', stay)],
			noViewInstance
		);
		expect(plan.timeline).toBe(true);
		expect(plan.worklistOnly).toBe(false);
		expect(plan.recapRefresh).toHaveLength(2);
	});

	test('foreign on instance route schedules timeline and background recap refresh', () => {
		// Soft-revalidate outcomes are owned by TimelineSession tests.
		const plan = planTimelineRefresh([{ origin: 'foreign', revision: 2 }], viewable);
		expect(plan.timeline).toBe(true);
		expect(plan.worklistOnly).toBe(false);
		expect(plan.recapRefresh).toEqual([]);
		expect(plan.revalidateRecaps).toBe(true);
		expect(plan.background).toBe(true);
		expect(plan.holdOpenForms).toBe(true);
	});

	test('foreign on boot route only reloads the timeline', () => {
		const plan = planTimelineRefresh([{ origin: 'foreign', revision: 2 }], noViewBoot);
		expect(plan.timeline).toBe(true);
		expect(plan.worklistOnly).toBe(false);
		expect(plan.recapRefresh).toEqual([]);
		expect(plan.revalidateRecaps).toBe(false);
		expect(plan.background).toBe(false);
	});

	test('own stay plus foreign still batches timeline, recap, and background', () => {
		// Soft-swap / not-stale outcomes are owned by TimelineSession same-tick tests.
		const addr = taskAddr();
		const plan = planTimelineRefresh(
			[change('stay', addr), { origin: 'foreign', revision: 2 }],
			viewable
		);
		expect(plan.timeline).toBe(true);
		expect(plan.revalidateRecaps).toBe(true);
		expect(plan.background).toBe(true);
		expect(plan.recapRefresh).toEqual([addr]);
	});

	test('own stay submitMany plus foreign still batches timeline in background', () => {
		// Remount-wins outcome is owned by TimelineSession same-tick remount test.
		const addr = taskAddr();
		const plan = planTimelineRefresh(
			[change('stay', addr, true), { origin: 'foreign', revision: 2 }],
			viewable
		);
		expect(plan.timeline).toBe(true);
		expect(plan.revalidateRecaps).toBe(true);
		expect(plan.background).toBe(true);
		expect(plan.recapRefresh).toEqual([addr]);
	});
});

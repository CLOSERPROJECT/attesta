import { describe, expect, test } from 'vitest';

import { normalizeTaskAddress, type TaskAddress } from '../task-address.js';
import {
	planBoardRefresh,
	type BoardRefreshFacts,
	type OwnDomainChange
} from './board-refresh-plan.js';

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

const ownDefaults = {
	formMode: 'none' as const,
	ownKeys: [] as string[],
	revalidateRecaps: true,
	background: false
};

const idleDefaults = {
	formMode: 'none' as const,
	ownKeys: [] as string[],
	revalidateRecaps: false,
	background: false
};

const viewable: BoardRefreshFacts = { scopeKind: 'instance', hasView: true };
const noViewInstance: BoardRefreshFacts = { scopeKind: 'instance', hasView: false };
const noViewBoot: BoardRefreshFacts = { scopeKind: 'boot', hasView: false };

describe('planBoardRefresh', () => {
	test('stay submitMany schedules timeline and recap refresh', () => {
		// Form remount outcome is owned by BoardSession tests; plan only decides schedule.
		const addr = taskAddr();
		const plan = planBoardRefresh([change('stay', addr, true)], viewable);
		expect(plan.timeline).toBe(true);
		expect(plan.worklistOnly).toBe(false);
		expect(plan.recapRefresh).toEqual([addr]);
		expect(plan.revalidateRecaps).toBe(true);
		expect(plan.background).toBe(false);
	});

	test('stay without submitMany keeps form mode none', () => {
		const addr = taskAddr();
		expect(planBoardRefresh([change('stay', addr)], viewable)).toEqual({
			timeline: true,
			worklistOnly: false,
			recapRefresh: [addr],
			...ownDefaults
		});
	});

	test('advance with a view reloads the timeline on instance scope', () => {
		const addr = taskAddr();
		expect(planBoardRefresh([change('advance', addr)], viewable)).toEqual({
			timeline: true,
			worklistOnly: false,
			recapRefresh: [addr],
			...ownDefaults
		});
	});

	test('advance with a view reloads the timeline on boot scope', () => {
		const addr = taskAddr();
		expect(
			planBoardRefresh([change('advance', addr)], {
				scopeKind: 'boot',
				hasView: true
			})
		).toEqual({
			timeline: true,
			worklistOnly: false,
			recapRefresh: [addr],
			...ownDefaults
		});
	});

	test('advance without a view hydrates the Worklist on instance scope', () => {
		const addr = taskAddr();
		expect(planBoardRefresh([change('advance', addr)], noViewInstance)).toEqual({
			timeline: false,
			worklistOnly: true,
			recapRefresh: [addr],
			...ownDefaults
		});
	});

	test('advance without a view does nothing extra on boot scope', () => {
		const addr = taskAddr();
		expect(planBoardRefresh([change('advance', addr)], noViewBoot)).toEqual({
			timeline: false,
			worklistOnly: false,
			recapRefresh: [addr],
			...ownDefaults
		});
	});

	test('leaving only refreshes the recap on instance scope', () => {
		const addr = taskAddr();
		expect(planBoardRefresh([change('leaving', addr)], viewable)).toEqual({
			timeline: false,
			worklistOnly: false,
			recapRefresh: [addr],
			...ownDefaults
		});
	});

	test('leaving only refreshes the recap on boot scope without a view', () => {
		const addr = taskAddr();
		expect(planBoardRefresh([change('leaving', addr)], noViewBoot)).toEqual({
			timeline: false,
			worklistOnly: false,
			recapRefresh: [addr],
			...ownDefaults
		});
	});

	test('two changes on the same address produce one recap refresh', () => {
		const addr = taskAddr();
		const plan = planBoardRefresh([change('stay', addr), change('advance', addr)], viewable);
		expect(plan.recapRefresh).toHaveLength(1);
		expect(plan.recapRefresh[0]).toBe(addr);
	});

	test('stay plus leaving keeps the timeline reload and drops worklistOnly', () => {
		const stay = taskAddr('register');
		const leaving = taskAddr('seal');
		const plan = planBoardRefresh(
			[change('leaving', leaving), change('stay', stay)],
			noViewInstance
		);
		expect(plan.timeline).toBe(true);
		expect(plan.worklistOnly).toBe(false);
		expect(plan.recapRefresh).toHaveLength(2);
	});

	test('foreign on instance scope schedules timeline and background recap refresh', () => {
		// Soft-revalidate / stale hold outcomes are owned by BoardSession tests.
		const plan = planBoardRefresh([{ origin: 'foreign', revision: 2 }], viewable);
		expect(plan.timeline).toBe(true);
		expect(plan.worklistOnly).toBe(false);
		expect(plan.recapRefresh).toEqual([]);
		expect(plan.revalidateRecaps).toBe(true);
		expect(plan.background).toBe(true);
	});

	test('foreign on boot scope only reloads the timeline', () => {
		expect(planBoardRefresh([{ origin: 'foreign', revision: 2 }], noViewBoot)).toEqual({
			timeline: true,
			worklistOnly: false,
			recapRefresh: [],
			...idleDefaults
		});
	});

	test('own stay plus foreign still batches timeline, recap, and background', () => {
		// Hold-exempt / not-stale outcomes are owned by BoardSession same-tick tests.
		const addr = taskAddr();
		const plan = planBoardRefresh(
			[change('stay', addr), { origin: 'foreign', revision: 2 }],
			viewable
		);
		expect(plan.timeline).toBe(true);
		expect(plan.revalidateRecaps).toBe(true);
		expect(plan.background).toBe(true);
		expect(plan.recapRefresh).toEqual([addr]);
	});

	test('own stay submitMany plus foreign still batches timeline in background', () => {
		// Remount-wins outcome is owned by BoardSession same-tick remount test.
		const addr = taskAddr();
		const plan = planBoardRefresh(
			[change('stay', addr, true), { origin: 'foreign', revision: 2 }],
			viewable
		);
		expect(plan.timeline).toBe(true);
		expect(plan.revalidateRecaps).toBe(true);
		expect(plan.background).toBe(true);
		expect(plan.recapRefresh).toEqual([addr]);
	});
});

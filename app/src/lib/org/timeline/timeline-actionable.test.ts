import { describe, expect, test } from 'vitest';

import type { TimelineSubstep, TimelineView } from '../timeline/types.js';
import {
	actionableAddressesFromTimeline,
	actionableSeededRefsFromTimeline,
	firstActionableAddress,
	formRefsFromTimeline,
	recapAddressesFromTimeline,
	soleActionableAddress,
	timelineSubstepShown
} from './timeline-model.svelte.js';

const base = {
	stream: 'pv-recovery',
	instance: '261102-1',
	label: 'Camion',
	status: 'active'
} as const;

function viewWithActionables(hrefs: { substepId: string; href: string }[]): TimelineView {
	return {
		...base,
		steps: [
			{
				stepId: '1',
				title: 'Step',
				substepCount: hrefs.length,
				expanded: true,
				substeps: hrefs.map((h) => ({
					substepId: h.substepId,
					title: h.substepId,
					status: 'todo',
					orgActionable: true,
					href: h.href
				}))
			}
		]
	};
}

describe('soleActionableAddress', () => {
	test('null when none or many; address when exactly one', () => {
		expect(soleActionableAddress({ ...base, steps: [] })).toBeNull();

		const one = viewWithActionables([
			{
				substepId: 'lot_processing.weigh',
				href: '/app/pv-recovery/i/261102-1/lot_processing/DA-1/weigh'
			}
		]);
		expect(soleActionableAddress(one)?.taskId).toBe('weigh');
		expect(firstActionableAddress(one)?.taskId).toBe('weigh');

		const many = viewWithActionables([
			{
				substepId: 'intake.register',
				href: '/app/pv-recovery/i/261102-1/intake/261102-1/register'
			},
			{
				substepId: 'lot_processing.weigh',
				href: '/app/pv-recovery/i/261102-1/lot_processing/DA-1/weigh'
			}
		]);
		expect(soleActionableAddress(many)).toBeNull();
		expect(firstActionableAddress(many)?.taskId).toBe('register');
	});

	test('seeded provisional Starts stay distinct for sole counting', () => {
		const manyLots = viewWithActionables([
			{
				substepId: 'lot_processing.weigh',
				href: '/app/pv-recovery/i/261102-1/lot_processing/new/weigh?seed.lotId=L1'
			},
			{
				substepId: 'lot_processing.weigh',
				href: '/app/pv-recovery/i/261102-1/lot_processing/new/weigh?seed.lotId=L2'
			}
		]);
		expect(soleActionableAddress(manyLots)).toBeNull();
		const refs = actionableSeededRefsFromTimeline(manyLots);
		expect(refs).toHaveLength(2);
		expect(refs.map((r) => r.seed.lotId).sort()).toEqual(['L1', 'L2']);

		const oneLot = viewWithActionables([
			{
				substepId: 'lot_processing.weigh',
				href: '/app/pv-recovery/i/261102-1/lot_processing/new/weigh?seed.lotId=L9'
			}
		]);
		expect(soleActionableAddress(oneLot)?.taskId).toBe('weigh');
		expect(actionableSeededRefsFromTimeline(oneLot)[0]?.seed).toEqual({ lotId: 'L9' });
	});

	test('resolves Play boot …/new/{job}/{ji}/{task} hrefs', () => {
		const boot: TimelineView = {
			stream: 'pv-recovery',
			instance: '',
			mode: 'boot',
			label: 'pv-recovery',
			status: 'active',
			steps: [
				{
					stepId: '1',
					title: 'Intake',
					substepCount: 1,
					expanded: true,
					substeps: [
						{
							substepId: 'intake.truckArrive',
							title: 'Truck arrive',
							status: 'todo',
							orgActionable: true,
							href: '/app/pv-recovery/new/intake/new/truckArrive'
						}
					]
				}
			]
		};
		const addr = firstActionableAddress(boot);
		expect(addr).toMatchObject({
			stream: 'pv-recovery',
			instance: '',
			jobId: 'intake',
			taskId: 'truckArrive',
			provisionalJob: true
		});
	});
});

describe('actionableAddressesFromTimeline', () => {
	test('excludes upcoming; does not bulk-preload non-actionable forms', () => {
		const view: TimelineView = {
			...base,
			steps: [
				{
					stepId: '1',
					title: 'Step',
					substepCount: 2,
					expanded: true,
					substeps: [
						{
							substepId: 'intake.register',
							title: 'Register',
							status: 'todo',
							orgActionable: true,
							href: '/app/pv-recovery/i/261102-1/intake/261102-1/register'
						},
						{
							substepId: 'intake.photos',
							title: 'Photos',
							status: 'upcoming',
							orgActionable: false,
							href: '/app/pv-recovery/i/261102-1/intake/261102-1/photos'
						}
					]
				}
			]
		};
		expect(actionableAddressesFromTimeline(view).map((a) => a.taskId)).toEqual(['register']);
	});
});

describe('recapAddressesFromTimeline', () => {
	test('includes submitMany and substeps with submissions', () => {
		const view: TimelineView = {
			...base,
			steps: [
				{
					stepId: '1',
					title: 'Step',
					substepCount: 3,
					expanded: true,
					substeps: [
						{
							substepId: 'intake.register',
							title: 'Register',
							status: 'done',
							href: '/app/pv-recovery/i/261102-1/intake/261102-1/register',
							submissions: [{ timestamp: '2024-01-01T00:00:00Z' }]
						},
						{
							substepId: 'intake.photos',
							title: 'Photos',
							status: 'todo',
							orgActionable: true,
							submitMany: true,
							href: '/app/pv-recovery/i/261102-1/intake/261102-1/photos'
						},
						{
							substepId: 'intake.skip',
							title: 'Skip',
							status: 'todo',
							href: '/app/pv-recovery/i/261102-1/intake/261102-1/skip'
						}
					]
				}
			]
		};
		const addrs = recapAddressesFromTimeline(view);
		expect(addrs.map((a) => a.taskId).sort()).toEqual(['photos', 'register']);
	});

	test('skips provisional /new job instances (no Submission address)', () => {
		const view: TimelineView = {
			...base,
			steps: [
				{
					stepId: '2',
					title: 'Lots',
					substepCount: 2,
					expanded: true,
					rows: [
						{
							id: 'lot_processing.eligible',
							label: 'Eligible',
							expanded: false,
							substeps: [
								{
									substepId: 'lot_processing.markProgress',
									title: 'Segna avanzamento',
									status: 'upcoming',
									submitMany: true,
									href: '/app/pv-recovery/i/261102-1/lot_processing/new/markProgress?seed.lotId=L1'
								},
								{
									substepId: 'lot_processing.weigh',
									title: 'Pesa',
									status: 'upcoming',
									href: '/app/pv-recovery/i/261102-1/lot_processing/DA-1/weigh',
									submissions: [{ timestamp: '2024-01-01T00:00:00Z' }]
								}
							]
						}
					]
				}
			]
		};
		expect(recapAddressesFromTimeline(view).map((a) => a.taskId)).toEqual(['weigh']);
	});
});

describe('timelineSubstepShown', () => {
	const stream = 'pv-recovery';
	const instance = '261102-1';
	const notMine: TimelineSubstep = {
		substepId: 'lot_processing.weigh',
		title: 'Pesa',
		status: 'upcoming',
		orgActionable: false,
		forMyRole: false,
		href: `/app/${stream}/i/${instance}/lot_processing/CO-1/weigh`
	};
	const lockedMine: TimelineSubstep = {
		...notMine,
		forMyRole: true,
		href: `/app/${stream}/i/${instance}/lot_processing/DA-1/weigh`
	};
	const lockedFocusedNonMine: TimelineSubstep = {
		...notMine,
		href: `/app/${stream}/i/${instance}/lot_processing/DA-1/weigh`
	};
	const focusDA = {
		jobId: 'lot_processing',
		jobInstanceId: 'DA-1',
		taskId: 'weigh'
	} as const;

	test('showAll true shows everything; forMyRole false hidden when showAll off', () => {
		expect(timelineSubstepShown(notMine, { showAll: true })).toBe(true);
		expect(timelineSubstepShown(notMine, { showAll: false })).toBe(false);
	});

	test('showAll false + forMyRole true upcoming → shown', () => {
		expect(timelineSubstepShown(lockedMine, { showAll: false })).toBe(true);
	});

	test('showAll false + forMyRole true done → shown', () => {
		const doneForRole: TimelineSubstep = {
			...lockedMine,
			status: 'done',
			orgActionable: false
		};
		expect(timelineSubstepShown(doneForRole, { showAll: false })).toBe(true);
	});

	test('orgActionable alone does not show; focus/justCompleted pin non-mine', () => {
		const actionableNotMine: TimelineSubstep = {
			...notMine,
			status: 'todo',
			orgActionable: true,
			forMyRole: false
		};
		expect(timelineSubstepShown(actionableNotMine, { showAll: false })).toBe(false);
		expect(
			timelineSubstepShown(lockedFocusedNonMine, {
				showAll: false,
				focus: focusDA,
				stream,
				instance
			})
		).toBe(true);
		expect(
			timelineSubstepShown(notMine, {
				showAll: false,
				focus: focusDA,
				stream,
				instance
			})
		).toBe(false);
		expect(
			timelineSubstepShown(
				{ ...notMine, href: undefined },
				{ showAll: false, focus: focusDA, stream, instance }
			)
		).toBe(false);
		expect(
			timelineSubstepShown(notMine, {
				showAll: false,
				stream,
				instance,
				justCompleted: {
					has: (a) => a.jobInstanceId === 'CO-1' && a.taskId === 'weigh'
				}
			})
		).toBe(true);
	});
});

describe('formRefsFromTimeline', () => {
	const at = (jobInstance: string, taskId: string) =>
		`/app/pv-recovery/i/261102-1/lot/${jobInstance}/${taskId}`;
	const view = viewWithActionables([
		{ substepId: 'lot.weigh', href: at('L1', 'weigh') },
		{ substepId: 'lot.close', href: at('L1', 'close') },
		{ substepId: 'lot.lock', href: at('L1', 'lock') },
		{ substepId: 'lot.sort', href: `${at('new', 'sort')}?seed.lotId=L2` }
	]);
	const [, close, lock, sort] = view.steps[0]!.substeps!;
	Object.assign(close!, { status: 'upcoming', orgActionable: false });
	Object.assign(lock!, { status: 'done', orgActionable: false });
	Object.assign(sort!, { status: 'upcoming', orgActionable: false });

	test('adds a blocked Task once its body is open, with its seed; never a done one', () => {
		const refs = (open: boolean) =>
			formRefsFromTimeline(view, { isBodyOpen: () => open, orphan: null }).map((r) => [
				r.address.taskId,
				r.seed
			]);
		expect(refs(false)).toEqual([['weigh', {}]]);
		expect(refs(true)).toEqual([
			['weigh', {}],
			['close', {}],
			['sort', { lotId: 'L2' }]
		]);
	});

	test('adds a focused Task without a card', () => {
		const orphan = actionableAddressesFromTimeline(view)[0]!;
		const refs = formRefsFromTimeline({ ...base, steps: [] }, { isBodyOpen: () => false, orphan });
		expect(refs).toEqual([{ address: orphan, seed: {} }]);
	});
});

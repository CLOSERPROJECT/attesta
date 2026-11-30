import { describe, expect, test } from 'vitest';

import type { TimelineSubstep, TimelineView } from '../timeline/types.js';
import { deepestActionableDrill } from './board-actionable-drill.js';
import { projectVisibleSteps } from './board-timeline-model.svelte.js';

const stream = 'pv-recovery';
const instance = '261102-1';

function lotSub(
	lotId: string,
	taskId: string,
	opts: { orgActionable?: boolean; forMyRole?: boolean; status?: string } = {}
): TimelineSubstep {
	const orgActionable = opts.orgActionable ?? false;
	return {
		substepId: `lot_processing.${taskId}`,
		title: taskId,
		status: opts.status ?? (orgActionable ? 'available' : 'locked'),
		orgActionable,
		forMyRole: opts.forMyRole ?? orgActionable,
		href: `/app/${stream}/i/${instance}/lot_processing/${lotId}/${taskId}`
	};
}

function visibleFrom(view: TimelineView) {
	return projectVisibleSteps(view, {
		showAll: false,
		focus: null,
		stream,
		instance
	});
}

describe('deepestActionableDrill', () => {
	test('sole actionable once-step → step + task + select', () => {
		const view: TimelineView = {
			mode: 'instance',
			stream,
			instance,
			label: 'Camion',
			status: 'active',
			steps: [
				{
					stepId: '1',
					title: 'Intake',
					substepCount: 2,
					expanded: true,
					substeps: [
						{
							substepId: 'intake.arrive',
							title: 'Arrive',
							status: 'done',
							orgActionable: false,
							forMyRole: true,
							href: `/app/${stream}/i/${instance}/intake/${instance}/arrive`
						},
						{
							substepId: 'intake.register',
							title: 'Register',
							status: 'available',
							orgActionable: true,
							forMyRole: true,
							href: `/app/${stream}/i/${instance}/intake/${instance}/register`
						}
					]
				}
			]
		};
		const drill = deepestActionableDrill(visibleFrom(view));
		expect(drill.frames.map((f) => f.kind)).toEqual(['step', 'task']);
		expect(drill.select?.address.taskId).toBe('register');
	});

	test('one step, two actionable rows → stop at step', () => {
		const view: TimelineView = {
			mode: 'instance',
			stream,
			instance,
			label: 'Camion',
			status: 'active',
			steps: [
				{
					stepId: '2',
					title: 'Lots',
					substepCount: 2,
					expanded: true,
					rows: [
						{
							id: 'lot_processing.DA-1',
							label: 'DA-1',
							expanded: true,
							substeps: [lotSub('DA-1', 'weigh', { orgActionable: true, forMyRole: true })]
						},
						{
							id: 'lot_processing.CO-1',
							label: 'CO-1',
							expanded: true,
							substeps: [lotSub('CO-1', 'weigh', { orgActionable: true, forMyRole: true })]
						}
					]
				}
			]
		};
		const drill = deepestActionableDrill(visibleFrom(view));
		expect(drill.select).toBeUndefined();
		expect(drill.frames).toEqual([{ kind: 'step', stepId: '2' }]);
	});

	test('one step, one actionable row, two actionable tasks → stop at row', () => {
		const view: TimelineView = {
			mode: 'instance',
			stream,
			instance,
			label: 'Camion',
			status: 'active',
			steps: [
				{
					stepId: '2',
					title: 'Lots',
					substepCount: 1,
					expanded: true,
					rows: [
						{
							id: 'lot_processing.DA-1',
							label: 'DA-1',
							expanded: true,
							substeps: [
								lotSub('DA-1', 'weigh', { orgActionable: true, forMyRole: true }),
								lotSub('DA-1', 'containers', { orgActionable: true, forMyRole: true })
							]
						},
						{
							id: 'lot_processing.CO-1',
							label: 'CO-1',
							expanded: true,
							substeps: [
								lotSub('CO-1', 'weigh', {
									orgActionable: false,
									forMyRole: false,
									status: 'locked'
								})
							]
						}
					]
				}
			]
		};
		const drill = deepestActionableDrill(visibleFrom(view));
		expect(drill.select).toBeUndefined();
		expect(drill.frames).toEqual([
			{ kind: 'step', stepId: '2' },
			{ kind: 'row', stepId: '2', rowId: 'lot_processing.DA-1' }
		]);
	});

	test('two actionable steps → empty frames', () => {
		const view: TimelineView = {
			mode: 'instance',
			stream,
			instance,
			label: 'Camion',
			status: 'active',
			steps: [
				{
					stepId: '1',
					title: 'Intake',
					substepCount: 1,
					expanded: true,
					substeps: [
						{
							substepId: 'intake.register',
							title: 'Register',
							status: 'available',
							orgActionable: true,
							forMyRole: true,
							href: `/app/${stream}/i/${instance}/intake/${instance}/register`
						}
					]
				},
				{
					stepId: '2',
					title: 'Lots',
					substepCount: 1,
					expanded: true,
					rows: [
						{
							id: 'lot_processing.DA-1',
							label: 'DA-1',
							expanded: true,
							substeps: [lotSub('DA-1', 'weigh', { orgActionable: true, forMyRole: true })]
						}
					]
				}
			]
		};
		const drill = deepestActionableDrill(visibleFrom(view));
		expect(drill).toEqual({ frames: [] });
	});

	test('one actionable among locked siblings → open that task', () => {
		const view: TimelineView = {
			mode: 'instance',
			stream,
			instance,
			label: 'Camion',
			status: 'active',
			steps: [
				{
					stepId: '2',
					title: 'Lots',
					substepCount: 1,
					expanded: true,
					rows: [
						{
							id: 'lot_processing.DA-1',
							label: 'DA-1',
							expanded: true,
							substeps: [
								lotSub('DA-1', 'startLot', {
									orgActionable: false,
									forMyRole: true,
									status: 'done'
								}),
								lotSub('DA-1', 'weigh', { orgActionable: true, forMyRole: true }),
								lotSub('DA-1', 'close', {
									orgActionable: false,
									forMyRole: true,
									status: 'locked'
								})
							]
						}
					]
				}
			]
		};
		const drill = deepestActionableDrill(visibleFrom(view));
		expect(drill.frames.map((f) => f.kind)).toEqual(['step', 'row', 'task']);
		expect(drill.select?.address.taskId).toBe('weigh');
		expect(drill.select?.address.jobInstanceId).toBe('DA-1');
	});
});

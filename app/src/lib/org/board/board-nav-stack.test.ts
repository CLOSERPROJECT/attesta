import { describe, expect, test } from 'vitest';

import type { TaskAddress } from '../task-address.js';
import type { TimelineSubstep, TimelineView } from '../timeline/types.js';
import type { Worklist } from '../types.js';
import { resolveTaskDeepLink } from '../worklist-nav.js';
import {
	BoardNavStack,
	deepLinkGateClearsStack,
	transition,
	type NavFrame,
	type NavState
} from './board-nav-stack.svelte.js';
import {
	addressVisibleOnTimeline,
	projectVisibleSteps,
	type VisibleStep
} from './board-timeline-model.svelte.js';
import type { BoardTaskFocus } from './board-url.js';

const base = {
	stream: 'pv-recovery',
	instance: '261102-1',
	label: 'Camion',
	status: 'active'
} as const;

const stream = base.stream;
const instance = base.instance;

function lotSub(
	lotId: string,
	opts: { orgActionable?: boolean; forMyRole?: boolean; status?: string } = {}
): TimelineSubstep {
	const orgActionable = opts.orgActionable ?? false;
	return {
		substepId: 'lot_processing.weigh',
		title: 'Pesa',
		status: opts.status ?? (orgActionable ? 'available' : 'locked'),
		orgActionable,
		forMyRole: opts.forMyRole ?? orgActionable,
		href: `/app/${stream}/i/${instance}/lot_processing/${lotId}/weigh`
	};
}

function multiLotView(): TimelineView {
	return {
		...base,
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
						substeps: [lotSub('DA-1', { orgActionable: true, forMyRole: true })]
					},
					{
						id: 'lot_processing.CO-1',
						label: 'CO-1',
						expanded: true,
						substeps: [lotSub('CO-1', { orgActionable: true, forMyRole: true })]
					}
				]
			}
		]
	};
}

function flatStepView(): TimelineView {
	return {
		...base,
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
			}
		]
	};
}

/** Flat step 1 with done 1.1 (forMyRole + submissions) — the bug repro outline. */
function flatDoneTaskView(): TimelineView {
	return {
		...base,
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
						status: 'done',
						orgActionable: false,
						forMyRole: true,
						href: `/app/${stream}/i/${instance}/intake/${instance}/register`,
						submissions: [{ timestamp: '2025-01-01T00:00:00Z' }]
					}
				]
			}
		]
	};
}

function worklistRegisterDone(): Worklist {
	return {
		jobs: [
			{
				jobId: 'intake',
				canStart: false,
				repeatable: true,
				startLabel: 'Start',
				taskIds: ['register'],
				tasks: [{ id: 'register', title: 'Register', roles: ['administration'] }],
				instances: [
					{
						id: instance,
						label: instance,
						tasks: { register: 'done' }
					}
				]
			}
		]
	};
}

const addrDA = (): TaskAddress => ({
	stream,
	instance,
	jobId: 'lot_processing',
	jobInstanceId: 'DA-1',
	taskId: 'weigh',
	provisionalJob: false
});

const addrRegister = (): TaskAddress => ({
	stream,
	instance,
	jobId: 'intake',
	jobInstanceId: instance,
	taskId: 'register',
	provisionalJob: false
});

const focusDA: BoardTaskFocus = {
	jobId: 'lot_processing',
	jobInstanceId: 'DA-1',
	taskId: 'weigh'
};

const empty: NavState = { frames: [] };

function ctx(view: TimelineView | null, visibleSteps?: VisibleStep[] | null) {
	return { view, visibleSteps: visibleSteps ?? null };
}

describe('BoardNavStack transition — push/pop', () => {
	test('legal push step → row → task emits select', () => {
		const view = multiLotView();
		let state = empty;

		const step = transition(state, { type: 'push', frame: { kind: 'step', stepId: '2' } }, ctx(view));
		expect(step.ok).toBe(true);
		expect(step.effects).toEqual([]);
		state = step.state;

		const row = transition(
			state,
			{
				type: 'push',
				frame: { kind: 'row', stepId: '2', rowId: 'lot_processing.DA-1' }
			},
			ctx(view)
		);
		expect(row.ok).toBe(true);
		state = row.state;

		const task = transition(
			state,
			{ type: 'push', frame: { kind: 'task', address: addrDA() } },
			ctx(view)
		);
		expect(task.ok).toBe(true);
		expect(task.effects).toEqual([{ type: 'select', address: addrDA() }]);
		expect(task.state.frames.map((f) => f.kind)).toEqual(['step', 'row', 'task']);
	});

	test('legal push task atop flat step emits select', () => {
		const view = flatStepView();
		let state = empty;
		state = transition(
			state,
			{ type: 'push', frame: { kind: 'step', stepId: '1' } },
			ctx(view)
		).state;

		const task = transition(
			state,
			{ type: 'push', frame: { kind: 'task', address: addrRegister() } },
			ctx(view)
		);
		expect(task.ok).toBe(true);
		expect(task.effects).toEqual([{ type: 'select', address: addrRegister() }]);
	});

	test('pop past task emits clearSelection; popTo stream clears', () => {
		const view = multiLotView();
		const stacked: NavState = {
			frames: [
				{ kind: 'step', stepId: '2' },
				{ kind: 'row', stepId: '2', rowId: 'lot_processing.DA-1' },
				{ kind: 'task', address: addrDA() }
			]
		};

		const popped = transition(stacked, { type: 'pop' }, ctx(view));
		expect(popped.ok).toBe(true);
		expect(popped.effects).toEqual([{ type: 'clearSelection' }]);
		expect(popped.state.frames).toHaveLength(2);

		const toStream = transition(stacked, { type: 'popTo', index: -1 }, ctx(view));
		expect(toStream.ok).toBe(true);
		expect(toStream.state.frames).toEqual([]);
		expect(toStream.effects).toEqual([{ type: 'clearSelection' }]);

		const toStep = transition(stacked, { type: 'popTo', index: 0 }, ctx(view));
		expect(toStep.state.frames).toEqual([{ kind: 'step', stepId: '2' }]);
		expect(toStep.effects).toEqual([{ type: 'clearSelection' }]);
	});

	test('leaveScope empties stack and clears selection when on task', () => {
		const view = multiLotView();
		const stacked: NavState = {
			frames: [
				{ kind: 'step', stepId: '2' },
				{ kind: 'task', address: addrDA() }
			]
		};
		const left = transition(stacked, { type: 'leaveScope' }, ctx(view));
		expect(left.ok).toBe(true);
		expect(left.state.frames).toEqual([]);
		expect(left.effects).toEqual([{ type: 'clearSelection' }]);

		const fromStep = transition(
			{ frames: [{ kind: 'step', stepId: '2' }] },
			{ type: 'leaveScope' },
			ctx(view)
		);
		expect(fromStep.effects).toEqual([]);
		expect(fromStep.state.frames).toEqual([]);
	});
});

describe('BoardNavStack transition — illegal push', () => {
	test('refuses illegal push with ok:false and unchanged state', () => {
		const view = multiLotView();

		const fromStream = transition(
			empty,
			{
				type: 'push',
				frame: { kind: 'row', stepId: '2', rowId: 'lot_processing.DA-1' }
			},
			ctx(view)
		);
		expect(fromStream.ok).toBe(false);
		expect(fromStream.state).toBe(empty);
		expect(fromStream.effects).toEqual([]);

		const stepOnly = transition(
			empty,
			{ type: 'push', frame: { kind: 'step', stepId: '2' } },
			ctx(view)
		).state;

		const taskOnStepWithRows = transition(
			stepOnly,
			{ type: 'push', frame: { kind: 'task', address: addrDA() } },
			ctx(view)
		);
		expect(taskOnStepWithRows.ok).toBe(false);
		expect(taskOnStepWithRows.state).toBe(stepOnly);

		const row = transition(
			stepOnly,
			{
				type: 'push',
				frame: { kind: 'row', stepId: '2', rowId: 'lot_processing.DA-1' }
			},
			ctx(view)
		).state;

		const wrongLot = transition(
			row,
			{
				type: 'push',
				frame: {
					kind: 'task',
					address: { ...addrDA(), jobInstanceId: 'CO-1' }
				}
			},
			ctx(view)
		);
		expect(wrongLot.ok).toBe(false);

		const secondStep = transition(
			stepOnly,
			{ type: 'push', frame: { kind: 'step', stepId: '1' } },
			ctx(view)
		);
		expect(secondStep.ok).toBe(false);
	});
});

describe('BoardNavStack transition — restore', () => {
	test('restore multi-lot focus builds step → row → task and selects', () => {
		const view = multiLotView();
		const result = transition(empty, { type: 'restore', focus: focusDA }, ctx(view));
		expect(result.ok).toBe(true);
		expect(result.state.frames).toEqual([
			{ kind: 'step', stepId: '2' },
			{ kind: 'row', stepId: '2', rowId: 'lot_processing.DA-1' },
			{ kind: 'task', address: addrDA() }
		]);
		expect(result.effects).toEqual([{ type: 'select', address: addrDA() }]);
	});

	test('restore flat-step focus builds step → task', () => {
		const view = flatStepView();
		const focus: BoardTaskFocus = {
			jobId: 'intake',
			jobInstanceId: instance,
			taskId: 'register'
		};
		const result = transition(empty, { type: 'restore', focus }, ctx(view));
		expect(result.ok).toBe(true);
		expect(result.state.frames.map((f) => f.kind)).toEqual(['step', 'task']);
		expect(result.effects).toEqual([{ type: 'select', address: addrRegister() }]);
	});

	test('restore refuses when focus missing from view', () => {
		const view = multiLotView();
		const result = transition(
			empty,
			{
				type: 'restore',
				focus: { jobId: 'missing', jobInstanceId: 'x', taskId: 'y' }
			},
			ctx(view)
		);
		expect(result.ok).toBe(false);
		expect(result.state).toBe(empty);
	});
});

describe('BoardNavStack transition — clamp', () => {
	test('clamp pops while top frame absent from projection', () => {
		const view = multiLotView();
		// Role-filter: both lots visible initially
		const bothVisible = projectVisibleSteps(view, {
			showAll: false,
			focus: null,
			stream,
			instance
		});
		expect(bothVisible[0]!.rows).toHaveLength(2);

		const stacked: NavState = {
			frames: [
				{ kind: 'step', stepId: '2' },
				{ kind: 'row', stepId: '2', rowId: 'lot_processing.CO-1' },
				{
					kind: 'task',
					address: { ...addrDA(), jobInstanceId: 'CO-1' }
				}
			]
		};

		// Drop CO-1 via forMyRole false (not merely non-actionable)
		view.steps[0]!.rows![1]!.substeps = [
			lotSub('CO-1', { orgActionable: false, forMyRole: false })
		];
		const daOnly = projectVisibleSteps(view, {
			showAll: false,
			focus: null,
			stream,
			instance
		});
		expect(daOnly[0]!.rows).toHaveLength(1);
		expect(daOnly[0]!.rows![0]!.row.id).toBe('lot_processing.DA-1');

		const clamped = transition(stacked, { type: 'clamp' }, ctx(view, daOnly));
		expect(clamped.ok).toBe(true);
		// Task + row gone; step '2' still in projection
		expect(clamped.state.frames).toEqual([{ kind: 'step', stepId: '2' }]);
		expect(clamped.effects).toEqual([{ type: 'clearSelection' }]);
	});

	test('clamp no-op when top still visible', () => {
		const view = multiLotView();
		const visible = projectVisibleSteps(view, {
			showAll: false,
			focus: null,
			stream,
			instance
		});
		const stacked: NavState = {
			frames: [
				{ kind: 'step', stepId: '2' },
				{ kind: 'row', stepId: '2', rowId: 'lot_processing.DA-1' }
			]
		};
		const clamped = transition(stacked, { type: 'clamp' }, ctx(view, visible));
		expect(clamped.state.frames).toEqual(stacked.frames);
		expect(clamped.effects).toEqual([]);
	});
});

describe('BoardNavStack shell', () => {
	test('dispatch updates main/bars; illegal push leaves state', () => {
		const stack = new BoardNavStack();
		const view = multiLotView();
		stack.setView(view);

		expect(stack.main).toBe('stream');
		expect(stack.bars).toEqual([]);

		const refused = stack.dispatch({
			type: 'push',
			frame: { kind: 'task', address: addrDA() }
		});
		expect(refused.ok).toBe(false);
		expect(stack.main).toBe('stream');

		stack.dispatch({ type: 'push', frame: { kind: 'step', stepId: '2' } });
		expect((stack.main as NavFrame).kind).toBe('step');
		expect(stack.bars).toHaveLength(1);

		stack.dispatch({
			type: 'push',
			frame: { kind: 'row', stepId: '2', rowId: 'lot_processing.DA-1' }
		});
		const pushed = stack.dispatch({
			type: 'push',
			frame: { kind: 'task', address: addrDA() }
		});
		expect(pushed.effects[0]).toEqual({ type: 'select', address: addrDA() });
		expect((stack.main as NavFrame).kind).toBe('task');
		expect(stack.bars.map((f) => f.kind)).toEqual(['step', 'row', 'task']);

		stack.dispatch({ type: 'leaveScope' });
		expect(stack.main).toBe('stream');
		expect(stack.bars).toEqual([]);
	});

	test('push refuses task when setView never ran (null #view)', () => {
		const stack = new BoardNavStack();
		stack.dispatch({ type: 'push', frame: { kind: 'step', stepId: '1' } });
		const refused = stack.dispatch({
			type: 'push',
			frame: { kind: 'task', address: addrRegister() }
		});
		expect(refused.ok).toBe(false);
		expect((stack.main as NavFrame).kind).toBe('step');
	});
});

describe('BoardNavStack — done 1.1 vs deep-link leaveScope race', () => {
	/**
	 * org-board: pushTask → select → URL ?task= → deep-link gate.
	 * Worklist rejects done (not actionable/unavailable). Buggy host then
	 * clearFocus → leaveScope, dumping the user back to stream step list.
	 * Outline presence must authorize keeping the task frame.
	 */
	test('deepLinkGateClearsStack: outline authorizes done; orphan still clears', () => {
		expect(deepLinkGateClearsStack('task', false)).toBe(false);
		expect(deepLinkGateClearsStack('home', true)).toBe(false);
		expect(deepLinkGateClearsStack('home', false)).toBe(true);
		expect(deepLinkGateClearsStack('myStream', false)).toBe(true);
	});

	test('stream → step → done 1.1 stays on task when gate respects outline', () => {
		const view = flatDoneTaskView();
		const addr = addrRegister();
		const stack = new BoardNavStack();
		stack.setView(view);

		stack.dispatch({ type: 'push', frame: { kind: 'step', stepId: '1' } });
		const pushed = stack.dispatch({
			type: 'push',
			frame: { kind: 'task', address: addr }
		});
		expect(pushed.ok).toBe(true);
		expect((stack.main as NavFrame).kind).toBe('task');
		expect(stack.bars).not.toHaveLength(0);

		const gate = resolveTaskDeepLink(
			addr.stream,
			addr.instance,
			addr.jobId,
			addr.jobInstanceId,
			addr.taskId,
			addr.provisionalJob,
			worklistRegisterDone()
		);
		// Worklist deep-link gate rejects done Tasks (form-mount law).
		expect(gate.kind).not.toBe('task');
		expect(addressVisibleOnTimeline(view, addr)).toBe(true);

		if (deepLinkGateClearsStack(gate.kind, addressVisibleOnTimeline(view, addr))) {
			stack.dispatch({ type: 'leaveScope' });
		}

		expect(stack.main).not.toBe('stream');
		expect((stack.main as NavFrame).kind).toBe('task');
		expect(stack.bars.map((f) => f.kind)).toEqual(['step', 'task']);
	});
});

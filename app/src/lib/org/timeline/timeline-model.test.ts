import { describe, expect, test, vi } from 'vitest';

import type { TaskAddress } from '../task-address.js';
import type { TimelineSubstep, TimelineView } from './types.js';
import type { TaskStatus } from '../types.js';
import { TimelineEmbedOpen } from './timeline-embed-open.svelte.js';
import { TimelineJustCompleted } from './timeline-just-completed.svelte.js';
import { TimelineRowAppeared } from './timeline-row-appeared.svelte.js';
import {
	TimelineModel,
	addressVisibleOnTimeline,
	actNowOpenIndex,
	projectVisibleSteps,
	timelineSubstepShown
} from './timeline-model.svelte.js';
import type { TimelineTaskFocus } from './timeline-url.js';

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
	opts: { orgActionable?: boolean; forMyRole?: boolean; status?: TaskStatus } = {}
): TimelineSubstep {
	const orgActionable = opts.orgActionable ?? false;
	return {
		substepId: 'lot_processing.weigh',
		title: 'Pesa',
		status: opts.status ?? (orgActionable ? 'todo' : 'upcoming'),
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
						substeps: [lotSub('CO-1', { orgActionable: false, forMyRole: false })]
					}
				]
			}
		]
	};
}

function soleActionableView(): TimelineView {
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
						status: 'todo',
						orgActionable: true,
						forMyRole: true,
						href: `/app/${stream}/i/${instance}/intake/${instance}/register`
					}
				]
			}
		]
	};
}

const focusDA: TimelineTaskFocus = {
	jobId: 'lot_processing',
	jobInstanceId: 'DA-1',
	taskId: 'weigh'
};

const addrDA = (): TaskAddress => ({
	stream,
	instance,
	jobId: 'lot_processing',
	jobInstanceId: 'DA-1',
	taskId: 'weigh',
	provisionalJob: false
});

describe('TimelineModel visibility', () => {
	test('forMyRole filter: mine shown; other-role sibling hidden', () => {
		const view = multiLotView();
		view.steps[0]!.rows![1]!.substeps = [lotSub('CO-1', { orgActionable: true, forMyRole: true })];

		const projected = projectVisibleSteps(view, {
			showAll: false,
			focus: null,
			stream,
			instance
		});
		expect(projected).toHaveLength(1);
		expect(projected[0]!.rows).toHaveLength(2);
		expect(projected[0]!.rows!.every((r) => r.substeps.every((s) => s.sub.forMyRole))).toBe(true);

		const otherRoleSibling = multiLotView();
		const mineOnly = projectVisibleSteps(otherRoleSibling, {
			showAll: false,
			focus: null,
			stream,
			instance
		});
		expect(mineOnly[0]!.rows).toHaveLength(1);
		expect(mineOnly[0]!.rows![0]!.row.id).toBe('lot_processing.DA-1');
	});

	test('locked forMyRole true is shown; orgActionable alone is not', () => {
		const lockedMine = lotSub('DA-1', {
			orgActionable: false,
			forMyRole: true,
			status: 'upcoming'
		});
		expect(timelineSubstepShown(lockedMine, { showAll: false })).toBe(true);

		const actionableNotMine = lotSub('CO-1', {
			orgActionable: true,
			forMyRole: false,
			status: 'todo'
		});
		expect(timelineSubstepShown(actionableNotMine, { showAll: false })).toBe(false);
	});

	test('forMyRole done is shown', () => {
		const doneForRole = lotSub('DA-1', {
			orgActionable: false,
			forMyRole: true,
			status: 'done'
		});
		expect(timelineSubstepShown(doneForRole, { showAll: false })).toBe(true);
	});

	test('multi-lot: both forMyRole appear even if only one orgActionable', () => {
		const view = multiLotView();
		view.steps[0]!.rows![1]!.substeps = [
			lotSub('CO-1', {
				orgActionable: false,
				forMyRole: true,
				status: 'upcoming'
			})
		];
		const projected = projectVisibleSteps(view, {
			showAll: false,
			focus: null,
			stream,
			instance
		});
		expect(projected[0]!.rows).toHaveLength(2);
		expect(projected[0]!.rows!.map((r) => r.row.id)).toEqual([
			'lot_processing.DA-1',
			'lot_processing.CO-1'
		]);
		expect(
			projected[0]!.rows!.filter((r) => r.substeps.some((s) => s.sub.orgActionable))
		).toHaveLength(1);
	});

	test('focus pins non-mine; CO sibling not', () => {
		const view = multiLotView();
		view.steps[0]!.rows![0]!.substeps = [
			lotSub('DA-1', { orgActionable: false, forMyRole: false })
		];

		expect(
			timelineSubstepShown(view.steps[0]!.rows![0]!.substeps[0]!, {
				showAll: false,
				focus: focusDA,
				stream,
				instance
			})
		).toBe(true);
		expect(
			timelineSubstepShown(view.steps[0]!.rows![1]!.substeps[0]!, {
				showAll: false,
				focus: focusDA,
				stream,
				instance
			})
		).toBe(false);

		const projected = projectVisibleSteps(view, {
			showAll: false,
			focus: focusDA,
			stream,
			instance
		});
		expect(projected[0]!.rows).toHaveLength(1);
		expect(projected[0]!.rows![0]!.row.id).toBe('lot_processing.DA-1');
		expect(projected[0]!.rows![0]!.mark).toBe('2A');
	});

	test('sole actionable → selection + body open after applyLoadPolicy', () => {
		const syncUrl = vi.fn();
		const embed = new TimelineEmbedOpen();
		const model = new TimelineModel({ syncUrl, embedOpen: embed });
		model.setScope(stream, instance);
		model.setView(soleActionableView());

		expect(model.selection).toBeNull();
		model.applyLoadPolicy();

		expect(model.selection?.taskId).toBe('register');
		expect(syncUrl).toHaveBeenCalled();
		const sole = model.soleActionable!;
		expect(model.isBodyOpen(sole)).toBe(true);
		expect(model.isSelected(sole)).toBe(true);
	});

	test('address visible is instance-scoped', () => {
		const view = multiLotView();
		expect(addressVisibleOnTimeline(view, addrDA())).toBe(true);
		expect(
			addressVisibleOnTimeline(view, {
				...addrDA(),
				jobInstanceId: 'CO-1'
			})
		).toBe(true);
		expect(
			addressVisibleOnTimeline(view, {
				...addrDA(),
				jobInstanceId: 'XX-9'
			})
		).toBe(false);

		const syncUrl = vi.fn();
		const model = new TimelineModel({
			syncUrl,
			embedOpen: new TimelineEmbedOpen()
		});
		model.setScope(stream, instance);
		model.setView(view);
		expect(model.addressVisible(addrDA())).toBe(true);
		expect(model.addressVisible({ ...addrDA(), jobInstanceId: 'XX-9' })).toBe(false);
	});

	test('many actionables → applyLoadPolicy leaves selection empty', () => {
		const view = multiLotView();
		view.steps[0]!.rows![1]!.substeps = [lotSub('CO-1', { orgActionable: true, forMyRole: true })];
		const syncUrl = vi.fn();
		const model = new TimelineModel({
			syncUrl,
			embedOpen: new TimelineEmbedOpen()
		});
		model.setScope(stream, instance);
		model.setView(view);
		model.applyLoadPolicy();
		expect(model.selection).toBeNull();
		expect(syncUrl).not.toHaveBeenCalled();
		expect(model.isEmpty).toBe(false);
		expect(model.visibleSteps[0]!.rows).toHaveLength(2);
	});

	test('setFocusFromUrl selects and opens body', () => {
		const syncUrl = vi.fn();
		const embed = new TimelineEmbedOpen();
		const model = new TimelineModel({ syncUrl, embedOpen: embed });
		model.setScope(stream, instance);
		model.setView(multiLotView());
		model.setFocusFromUrl(focusDA);
		expect(model.selection).toEqual(focusDA);
		expect(model.isBodyOpen(addrDA())).toBe(true);
	});

	test('setFocusFromUrl same focus does not reopen after user collapse', () => {
		const syncUrl = vi.fn();
		const embed = new TimelineEmbedOpen();
		const model = new TimelineModel({ syncUrl, embedOpen: embed });
		model.setScope(stream, instance);
		model.setView(multiLotView());
		model.setFocusFromUrl(focusDA);
		expect(model.isBodyOpen(addrDA())).toBe(true);
		model.setBodyOpen(addrDA(), false);
		expect(model.isBodyOpen(addrDA())).toBe(false);
		model.setFocusFromUrl({ ...focusDA });
		expect(model.isBodyOpen(addrDA())).toBe(false);
		expect(model.selection).toEqual(focusDA);
	});

	// Collapse-all: embeds via collapseAllBodies; non-embed details via nest epoch (not step/row nests).
	test('collapseAllBodies closes open embed panels', () => {
		const syncUrl = vi.fn();
		const embed = new TimelineEmbedOpen();
		const model = new TimelineModel({ syncUrl, embedOpen: embed });
		model.setScope(stream, instance);
		model.setView(multiLotView());
		model.setBodyOpen(addrDA(), true);
		expect(model.isBodyOpen(addrDA())).toBe(true);
		model.collapseAllBodies();
		expect(model.isBodyOpen(addrDA())).toBe(false);
	});

	test('collapseAllBodies closes non-actionable preview leaves', () => {
		const syncUrl = vi.fn();
		const embed = new TimelineEmbedOpen();
		const model = new TimelineModel({ syncUrl, embedOpen: embed });
		model.setScope(stream, '');
		model.setView({
			stream,
			instance: '',
			label: stream,
			status: 'active',
			steps: [
				{
					stepId: '1',
					title: 'Ingresso',
					substepCount: 1,
					expanded: false,
					substeps: [
						{
							substepId: 'intake.register',
							title: 'Register',
							status: 'upcoming',
							orgActionable: false,
							forMyRole: true,
							href: `/app/${stream}/new/intake/new/register`
						}
					]
				}
			]
		});
		const addr: TaskAddress = {
			stream,
			instance: '',
			jobId: 'intake',
			jobInstanceId: '',
			taskId: 'register',
			provisionalJob: true
		};
		model.setBodyOpen(addr, true);
		expect(model.isBodyOpen(addr)).toBe(true);
		model.collapseAllBodies();
		expect(model.isBodyOpen(addr)).toBe(false);
	});

	test('closeLeavesUnder closes only listed branch leaves and clears act-now gate', () => {
		const syncUrl = vi.fn();
		const embed = new TimelineEmbedOpen();
		const model = new TimelineModel({ syncUrl, embedOpen: embed });
		model.setScope(stream, instance);
		const view = multiLotView();
		view.steps[0]!.rows![1]!.substeps = [
			lotSub('CO-1', { orgActionable: true, forMyRole: true, status: 'todo' })
		];
		model.setView(view);
		const addrCO = (): TaskAddress => ({
			stream,
			instance,
			jobId: 'lot_processing',
			jobInstanceId: 'CO-1',
			taskId: 'weigh',
			provisionalJob: false
		});
		model.setBodyOpen(addrDA(), true);
		model.setBodyOpen(addrCO(), true);
		expect(model.actNowOpen.pageActNowOpen).toBe(true);
		model.closeLeavesUnder(view.steps[0]!.rows![0]!.substeps);
		expect(model.isBodyOpen(addrDA())).toBe(false);
		expect(model.isBodyOpen(addrCO())).toBe(true);
		expect(model.actNowOpen.pageActNowOpen).toBe(true);
		model.closeLeavesUnder(view.steps[0]!.rows![1]!.substeps);
		expect(model.isBodyOpen(addrCO())).toBe(false);
		expect(model.actNowOpen.pageActNowOpen).toBe(false);
	});

	test('hasOpenSubstepBody tracks embed body map', () => {
		const syncUrl = vi.fn();
		const embed = new TimelineEmbedOpen();
		const model = new TimelineModel({ syncUrl, embedOpen: embed });
		model.setScope(stream, instance);
		model.setView(multiLotView());
		expect(model.hasOpenSubstepBody).toBe(false);
		model.setBodyOpen(addrDA(), true);
		expect(model.hasOpenSubstepBody).toBe(true);
		model.setBodyOpen(addrDA(), false);
		expect(model.hasOpenSubstepBody).toBe(false);
	});

	test('actNowOpen ignores open done/upcoming bodies', () => {
		const syncUrl = vi.fn();
		const embed = new TimelineEmbedOpen();
		const model = new TimelineModel({ syncUrl, embedOpen: embed });
		model.setScope(stream, instance);
		const view = multiLotView();
		view.steps[0]!.rows![0]!.substeps = [
			lotSub('DA-1', { orgActionable: true, forMyRole: true, status: 'todo' })
		];
		view.steps[0]!.rows![1]!.substeps = [
			lotSub('CO-1', { orgActionable: false, forMyRole: false, status: 'done' })
		];
		model.setView(view);
		expect(model.actNowOpen.pageActNowOpen).toBe(false);
		model.setBodyOpen(addrDA(), true);
		expect(model.actNowOpen.pageActNowOpen).toBe(true);
		model.setBodyOpen(addrDA(), false);
		const addrCO = (): TaskAddress => ({
			stream,
			instance,
			jobId: 'lot_processing',
			jobInstanceId: 'CO-1',
			taskId: 'weigh',
			provisionalJob: false
		});
		model.setBodyOpen(addrCO(), true);
		expect(model.hasOpenSubstepBody).toBe(true);
		expect(model.actNowOpen.pageActNowOpen).toBe(false);
		expect(
			actNowOpenIndex(view, {
				stream,
				instance,
				isBodyOpen: (addr, seed) => embed.isOpen(addr, seed)
			}).pageActNowOpen
		).toBe(false);
	});

	test('seeded provisional Start open isolates accordion bodies', () => {
		const syncUrl = vi.fn();
		const embed = new TimelineEmbedOpen();
		const model = new TimelineModel({ syncUrl, embedOpen: embed });
		model.setScope(stream, instance);
		const startAddr = (): TaskAddress => ({
			stream,
			instance,
			jobId: 'lot_processing',
			jobInstanceId: '',
			taskId: 'weigh',
			provisionalJob: true
		});
		model.setView({
			...base,
			steps: [
				{
					stepId: '2',
					title: 'Lavorazione',
					substepCount: 2,
					expanded: true,
					rows: [
						{
							id: 'lot_processing.L1',
							label: 'Lotto L1',
							expanded: true,
							substeps: [
								{
									substepId: 'lot_processing.weigh',
									title: 'Pesa bancali',
									status: 'todo',
									orgActionable: true,
									forMyRole: true,
									href: `/app/${stream}/i/${instance}/lot_processing/new/weigh?seed.lotId=L1`
								}
							]
						},
						{
							id: 'lot_processing.L2',
							label: 'Lotto L2',
							expanded: true,
							substeps: [
								{
									substepId: 'lot_processing.weigh',
									title: 'Pesa bancali',
									status: 'todo',
									orgActionable: true,
									forMyRole: true,
									href: `/app/${stream}/i/${instance}/lot_processing/new/weigh?seed.lotId=L2`
								}
							]
						}
					]
				}
			]
		});

		model.select(startAddr(), { lotId: 'L1' });
		expect(model.isBodyOpen(startAddr(), { lotId: 'L1' })).toBe(true);
		expect(model.isBodyOpen(startAddr(), { lotId: 'L2' })).toBe(false);
		expect(model.isSelected(startAddr(), { lotId: 'L1' })).toBe(true);
		expect(model.isSelected(startAddr(), { lotId: 'L2' })).toBe(false);
		expect(model.soleActionable).toBeNull();
		model.applyLoadPolicy();
		expect(model.selection?.taskId).toBe('weigh');
		expect(model.selectionSeed).toEqual({ lotId: 'L1' });
	});
});

describe('TimelineModel just-completed pin', () => {
	function doneOnlyView(): TimelineView {
		const view = multiLotView();
		view.steps[0]!.rows![0]!.substeps = [
			lotSub('DA-1', { orgActionable: false, forMyRole: false, status: 'done' })
		];
		view.steps[0]!.rows![1]!.substeps = [
			lotSub('CO-1', {
				orgActionable: false,
				forMyRole: false,
				status: 'upcoming'
			})
		];
		return view;
	}

	function modelWithPin(pin: TimelineJustCompleted = new TimelineJustCompleted()) {
		const syncUrl = vi.fn();
		const model = new TimelineModel({
			syncUrl,
			embedOpen: new TimelineEmbedOpen(),
			justCompleted: pin
		});
		model.setScope(stream, instance);
		model.setView(doneOnlyView());
		return { model, pin, syncUrl };
	}

	test('pin shows done under role-filter; clear hides', () => {
		const { model } = modelWithPin();
		const done = lotSub('DA-1', {
			orgActionable: false,
			forMyRole: false,
			status: 'done'
		});

		expect(
			timelineSubstepShown(done, {
				showAll: false,
				stream,
				instance,
				justCompleted: null
			})
		).toBe(false);

		model.pinJustCompleted(addrDA(), 'sub-9');
		expect(model.visibleSteps[0]!.rows).toHaveLength(1);
		expect(model.visibleSteps[0]!.rows![0]!.row.id).toBe('lot_processing.DA-1');

		expect(
			timelineSubstepShown(done, {
				showAll: false,
				stream,
				instance,
				justCompleted: {
					has: (a) => a.jobInstanceId === 'DA-1' && a.taskId === 'weigh'
				}
			})
		).toBe(true);

		model.clearJustCompleted();
		expect(model.visibleSteps).toHaveLength(0);
	});

	test('select / clearSelection / setFocusFromUrl clear pin when focus leaves', () => {
		const { model, pin } = modelWithPin();
		const addrCO = (): TaskAddress => ({
			...addrDA(),
			jobInstanceId: 'CO-1'
		});

		model.pinJustCompleted(addrDA());
		expect(model.visibleSteps[0]!.rows).toHaveLength(1);

		model.select(addrCO());
		expect(pin.get()).toBeNull();
		expect(model.visibleSteps[0]!.rows).toHaveLength(1);
		expect(model.visibleSteps[0]!.rows![0]!.row.id).toBe('lot_processing.CO-1');

		model.pinJustCompleted(addrDA());
		model.clearSelection();
		expect(pin.get()).toBeNull();
		expect(model.visibleSteps).toHaveLength(0);

		model.pinJustCompleted(addrDA());
		model.setFocusFromUrl({
			jobId: 'lot_processing',
			jobInstanceId: 'CO-1',
			taskId: 'weigh'
		});
		expect(pin.get()).toBeNull();
		expect(model.visibleSteps[0]!.rows![0]!.row.id).toBe('lot_processing.CO-1');
	});

	test('select same pinned address keeps pin', () => {
		const { model } = modelWithPin();
		model.pinJustCompleted(addrDA());
		model.select(addrDA());
		expect(model.visibleSteps[0]!.rows).toHaveLength(1);
	});

	test('showAll still shows everything; pin is irrelevant', () => {
		const { model } = modelWithPin();
		model.setShowAll(true);
		expect(model.visibleSteps[0]!.rows).toHaveLength(2);
		model.pinJustCompleted(addrDA());
		expect(model.visibleSteps[0]!.rows).toHaveLength(2);
	});

	test('showAll reveals logistic/line cards when forMyRole is false (admin-only viewer)', () => {
		const view = multiLotView();
		// Other-role lot stays forMyRole false (administration-only Gate).
		view.steps[0]!.rows![1]!.substeps = [
			lotSub('CO-1', { orgActionable: true, forMyRole: false, status: 'active' })
		];
		const model = new TimelineModel({ syncUrl: vi.fn() });
		model.setScope(stream, instance);
		model.setView(view);
		expect(model.showAll).toBe(false);
		expect(model.visibleSteps[0]!.rows?.map((r) => r.row.id)).toEqual([
			'lot_processing.DA-1'
		]);

		model.setShowAll(true);
		expect(model.visibleSteps[0]!.rows?.map((r) => r.row.id)).toEqual([
			'lot_processing.DA-1',
			'lot_processing.CO-1'
		]);
		expect(
			model.visibleSteps[0]!.rows!.some((r) => r.substeps.some((s) => !s.sub.forMyRole))
		).toBe(true);
	});

	test('two models sharing store retain pin across remount', () => {
		const shared = new TimelineJustCompleted();
		const first = modelWithPin(shared);
		first.model.pinJustCompleted(addrDA(), 'sub-remount');

		const second = modelWithPin(shared);
		expect(second.model.visibleSteps[0]!.rows).toHaveLength(1);
		expect(shared.get()?.submissionId).toBe('sub-remount');
	});

	test('isEmpty is false when only a pinned done card is visible', () => {
		const { model } = modelWithPin();
		expect(model.isEmpty).toBe(true);
		model.pinJustCompleted(addrDA());
		expect(model.isEmpty).toBe(false);
		expect(model.visibleSteps).toHaveLength(1);
	});
});

describe('done stream chrome policy', () => {
	test('done view defaults Show-all on with role chips; nest chips off; header chip on', () => {
		const view = multiLotView();
		view.status = 'done';
		const model = new TimelineModel({ syncUrl: vi.fn() });
		model.setScope(stream, instance);
		model.setView(view);

		expect(model.showAll).toBe(true);
		expect(model.presentation).toMatchObject({
			projectAll: true,
			showAllFilterVisible: true,
			nestStatusChips: false,
			instanceStatusChip: true,
			passportsAsideAutoVisible: true,
			dppRevealButtonVisible: false,
			archive: true
		});
		expect(model.presentation.projectAll).toBe(true);
		expect(model.presentation.showAllFilterVisible).toBe(true);
		expect(model.presentation.passportsAsideAutoVisible).toBe(true);
		expect(model.presentation.dppRevealButtonVisible).toBe(false);
		expect(model.isEmpty).toBe(false);
		expect(model.visibleSteps[0]!.rows).toHaveLength(2);
	});

	test('done view Show-all off applies role filter and hides role chips', () => {
		const view = multiLotView();
		view.status = 'done';
		const model = new TimelineModel({ syncUrl: vi.fn() });
		model.setScope(stream, instance);
		model.setView(view);
		model.setShowAll(false);

		expect(model.presentation).toMatchObject({
			projectAll: false,
			showAllFilterVisible: true,
			nestStatusChips: false,
			instanceStatusChip: true,
			archive: true
		});
		expect(model.presentation.projectAll).toBe(false);
		expect(model.visibleSteps[0]!.rows).toHaveLength(1);

		model.setShowAll(true);
		expect(model.presentation.projectAll).toBe(true);
		expect(model.visibleSteps[0]!.rows).toHaveLength(2);
	});

	test('SSE reload of done view keeps user Show-all off', () => {
		const view = multiLotView();
		view.status = 'done';
		const model = new TimelineModel({ syncUrl: vi.fn() });
		model.setScope(stream, instance);
		model.setView(view);
		model.setShowAll(false);

		const reloaded = multiLotView();
		reloaded.status = 'done';
		model.setView(reloaded);
		expect(model.showAll).toBe(false);
		expect(model.presentation.projectAll).toBe(false);
	});

	test('failed load then done again keeps user Show-all off', () => {
		const view = multiLotView();
		view.status = 'done';
		const model = new TimelineModel({ syncUrl: vi.fn() });
		model.setScope(stream, instance);
		model.setView(view);
		model.setShowAll(false);
		model.setView(null);

		const again = multiLotView();
		again.status = 'done';
		model.setView(again);
		expect(model.showAll).toBe(false);
	});

	test('new scope after done resets Show-all for active', () => {
		const done = multiLotView();
		done.status = 'done';
		const model = new TimelineModel({ syncUrl: vi.fn() });
		model.setScope(stream, instance);
		model.setView(done);
		expect(model.showAll).toBe(true);

		model.setScope(stream, 'other-instance');
		model.setView(multiLotView());
		expect(model.showAll).toBe(false);
		expect(model.presentation.projectAll).toBe(false);
	});

	test('active view keeps role-filter until Show all toggle', () => {
		const model = new TimelineModel({ syncUrl: vi.fn() });
		model.setScope(stream, instance);
		model.setView(multiLotView());

		expect(model.presentation.projectAll).toBe(false);
		expect(model.presentation.nestStatusChips).toBe(true);
		expect(model.presentation.instanceStatusChip).toBe(false);
		expect(model.presentation.passportsAsideAutoVisible).toBe(false);
		expect(model.presentation.dppRevealButtonVisible).toBe(true);
		expect(model.presentation.showAllFilterVisible).toBe(true);
		expect(model.visibleSteps[0]!.rows).toHaveLength(1);

		model.setShowAll(true);
		expect(model.presentation.projectAll).toBe(true);
		expect(model.presentation.dppRevealButtonVisible).toBe(true);
		expect(model.visibleSteps[0]!.rows).toHaveLength(2);
	});
});

describe('TimelineModel on an ended instance', () => {
	test('a focused Task whose card lost its form is not fetched as an orphan', () => {
		const model = new TimelineModel({ syncUrl: vi.fn() });
		model.setScope(stream, instance);
		const view = multiLotView();
		model.setView(view);
		const addr = { stream, instance, jobId: 'gone', jobInstanceId: 'x', taskId: 't' };
		model.select({ ...addr, provisionalJob: false });
		expect(model.orphanFocus).not.toBeNull();

		model.setView({
			...view,
			status: 'ended',
			outcome: { label: 'Rejected', reason: 'wet', by: 'Olga', at: '', atHuman: '' }
		});
		expect(model.ended).toBe(true);
		expect(model.orphanFocus).toBeNull();
	});
});

describe('TimelineModel row appeared (SSE nest rows)', () => {
	test('first setView seeds; later new row id flashes; scope change re-seeds', () => {
		const rowAppeared = new TimelineRowAppeared();
		const model = new TimelineModel({ syncUrl: vi.fn(), rowAppeared });
		model.setScope(stream, instance);
		model.setView(multiLotView());

		expect(model.isRowJustAppeared('lot_processing.DA-1')).toBe(false);
		expect(model.isRowJustAppeared('lot_processing.CO-1')).toBe(false);

		model.setView({
			...multiLotView(),
			steps: [
				{
					...multiLotView().steps[0]!,
					rows: [
						...(multiLotView().steps[0]!.rows ?? []),
						{
							id: 'lot_processing.NEW-1',
							label: 'NEW-1',
							expanded: true,
							substeps: [lotSub('NEW-1', { orgActionable: true, forMyRole: true })]
						}
					]
				}
			]
		});
		expect(model.isRowJustAppeared('lot_processing.DA-1')).toBe(false);
		expect(model.isRowJustAppeared('lot_processing.NEW-1')).toBe(true);

		model.clearRowAppeared('lot_processing.NEW-1');
		expect(model.isRowJustAppeared('lot_processing.NEW-1')).toBe(false);

		model.setScope(stream, 'other-instance');
		model.setView(multiLotView());
		expect(model.isRowJustAppeared('lot_processing.DA-1')).toBe(false);
		expect(model.isRowJustAppeared('lot_processing.CO-1')).toBe(false);
	});

	test('same-scope setScope does not reset appeared memory', () => {
		const rowAppeared = new TimelineRowAppeared();
		const model = new TimelineModel({ syncUrl: vi.fn(), rowAppeared });
		model.setScope(stream, instance);
		model.setView(multiLotView());
		model.setView({
			...multiLotView(),
			steps: [
				{
					...multiLotView().steps[0]!,
					rows: [
						...(multiLotView().steps[0]!.rows ?? []),
						{
							id: 'lot_processing.NEW-2',
							label: 'NEW-2',
							expanded: false,
							substeps: []
						}
					]
				}
			]
		});
		expect(model.isRowJustAppeared('lot_processing.NEW-2')).toBe(true);

		model.setScope(stream, instance);
		expect(model.isRowJustAppeared('lot_processing.NEW-2')).toBe(true);
	});

	test('setView(null) does not seed empty seen; next view still no-flash', () => {
		const rowAppeared = new TimelineRowAppeared();
		const model = new TimelineModel({ syncUrl: vi.fn(), rowAppeared });
		model.setScope(stream, instance);
		model.setView(null);
		model.setView(multiLotView());
		expect(model.isRowJustAppeared('lot_processing.DA-1')).toBe(false);
		expect(model.isRowJustAppeared('lot_processing.CO-1')).toBe(false);
	});

	test('setView quietAppear absorbs new row without ring flash', () => {
		const rowAppeared = new TimelineRowAppeared();
		const model = new TimelineModel({ syncUrl: vi.fn(), rowAppeared });
		model.setScope(stream, instance);
		model.setView(multiLotView());
		model.setView(
			{
				...multiLotView(),
				steps: [
					{
						...multiLotView().steps[0]!,
						rows: [
							...(multiLotView().steps[0]!.rows ?? []),
							{
								id: 'lot_processing.OWN-1',
								label: 'OWN-1',
								expanded: true,
								substeps: [lotSub('OWN-1', { orgActionable: true, forMyRole: true })]
							}
						]
					}
				]
			},
			{ quietAppear: true }
		);
		expect(model.isRowJustAppeared('lot_processing.OWN-1')).toBe(false);
	});
});

describe('actNowOpenIndex', () => {
	const sub = (id: string, status: TaskStatus): TimelineSubstep => ({
		substepId: id,
		title: id,
		status,
		href: `/app/s/i/inst/job/ji/${id}`
	});
	const view: TimelineView = {
		stream: 's',
		instance: 'inst',
		label: 'L',
		status: 'active',
		steps: [
			{
				stepId: 'A',
				title: 'A',
				substepCount: 1,
				expanded: true,
				rows: [
					{ id: 'r1', label: 'r1', expanded: true, substeps: [sub('t1', 'todo')] },
					{ id: 'r2', label: 'r2', expanded: true, substeps: [sub('t2', 'todo')] }
				]
			},
			{ stepId: 'B', title: 'B', substepCount: 1, expanded: true, substeps: [sub('t3', 'todo')] },
			{ stepId: 'C', title: 'C', substepCount: 1, expanded: true, substeps: [sub('a1', 'active')] }
		]
	};
	const lookup = (open: string[]) => ({
		stream: 's',
		instance: 'inst',
		isBodyOpen: (addr: { taskId: string }) => open.includes(addr.taskId)
	});

	test('open todo gates the page and marks ancestors only', () => {
		const idx = actNowOpenIndex(view, lookup(['t1']));
		expect(idx).toEqual({ pageActNowOpen: true, stepIds: ['A'], rowIds: ['r1'] });
	});
	test('direct step substep marks its step', () => {
		expect(actNowOpenIndex(view, lookup(['t3']))).toEqual({
			pageActNowOpen: true,
			stepIds: ['B'],
			rowIds: []
		});
	});
	test('open active body does not gate the page', () => {
		expect(actNowOpenIndex(view, lookup(['a1']))).toEqual({
			pageActNowOpen: false,
			stepIds: [],
			rowIds: []
		});
	});
	test('closed bodies and null view are empty', () => {
		expect(actNowOpenIndex(view, lookup([])).pageActNowOpen).toBe(false);
		expect(actNowOpenIndex(null, lookup(['t1'])).pageActNowOpen).toBe(false);
	});
});

import { displayStepTitle } from '../timeline/outline-label.js';
import type { TimelineView } from '../timeline/types.js';
import { taskAddressKey, type TaskAddress } from '../task-address.js';
import type { VisibleStep, VisibleSub } from './board-timeline-model.svelte.js';
import type { NavFrame } from './board-nav-stack.svelte.js';

export type FrameTitle = {
	mark: string;
	title: string;
};

/** Resolve bar / list label from the current view + visible projection. */
export function frameTitle(
	frame: NavFrame,
	view: TimelineView | null,
	visibleSteps: VisibleStep[]
): FrameTitle {
	if (frame.kind === 'step') {
		const vs = visibleSteps.find((v) => v.step.stepId === frame.stepId);
		if (vs) {
			return { mark: vs.mark, title: displayStepTitle(vs.step.title) };
		}
		const step = view?.steps.find((s) => s.stepId === frame.stepId);
		return {
			mark: frame.stepId,
			title: step ? displayStepTitle(step.title) : frame.stepId
		};
	}

	if (frame.kind === 'row') {
		const vs = visibleSteps.find((v) => v.step.stepId === frame.stepId);
		const row = vs?.rows?.find((r) => r.row.id === frame.rowId);
		if (row) {
			return { mark: row.mark, title: row.row.label };
		}
		const step = view?.steps.find((s) => s.stepId === frame.stepId);
		const raw = step?.rows?.find((r) => r.id === frame.rowId);
		return { mark: frame.rowId, title: raw?.label ?? frame.rowId };
	}

	const sub = findVisibleSub(visibleSteps, frame.address);
	if (sub) {
		return { mark: sub.mark, title: sub.sub.title };
	}
	return {
		mark: '',
		title: `${frame.address.jobId}.${frame.address.taskId}`
	};
}

export function findVisibleSub(
	visibleSteps: VisibleStep[],
	address: TaskAddress
): VisibleSub | null {
	const key = taskAddressKey(address);
	for (const vs of visibleSteps) {
		const subs = vs.rows ? vs.rows.flatMap((r) => r.substeps) : (vs.substeps ?? []);
		for (const s of subs) {
			if (s.address && taskAddressKey(s.address) === key) return s;
		}
	}
	return null;
}

export function findVisibleStep(
	visibleSteps: VisibleStep[],
	stepId: string
): VisibleStep | null {
	return visibleSteps.find((v) => v.step.stepId === stepId) ?? null;
}

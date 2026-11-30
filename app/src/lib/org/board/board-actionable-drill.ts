import type { NavFrame } from './board-nav-stack.svelte.js';
import type {
	SeededTaskRef,
	VisibleRow,
	VisibleStep,
	VisibleSub
} from './board-timeline-model.svelte.js';
import { parseTaskHref } from './board-url.js';

/** Bare-load stack path: auto-enter while each layer has exactly one orgActionable branch. */
export type ActionableDrill = {
	frames: NavFrame[];
	select?: SeededTaskRef;
};

function subActionable(sub: VisibleSub): boolean {
	return Boolean(sub.sub.orgActionable);
}

function rowHasActionable(row: VisibleRow): boolean {
	return row.substeps.some(subActionable);
}

function stepHasActionable(vs: VisibleStep): boolean {
	if (vs.rows && vs.rows.length > 0) return vs.rows.some(rowHasActionable);
	return (vs.substeps ?? []).some(subActionable);
}

function actionableTaskSubs(subs: VisibleSub[]): VisibleSub[] {
	return subs.filter((s) => subActionable(s) && s.address != null);
}

function seededRefFromSub(sub: VisibleSub): SeededTaskRef | null {
	if (!sub.address) return null;
	if (!sub.sub.href) return { address: sub.address, seed: {} };
	const parsed = parseTaskHref(sub.sub.href, sub.address.stream, sub.address.instance);
	if (!parsed) return { address: sub.address, seed: {} };
	return { address: parsed.address, seed: parsed.seed };
}

/**
 * Deepest unambiguous path over the visible outline, branching only on orgActionable.
 * Stops (partial frames, no select) when a layer has 0 or 2+ actionable children.
 */
export function deepestActionableDrill(visible: VisibleStep[]): ActionableDrill {
	const actionableSteps = visible.filter(stepHasActionable);
	if (actionableSteps.length !== 1) return { frames: [] };

	const vs = actionableSteps[0]!;
	const stepId = vs.step.stepId;
	const frames: NavFrame[] = [{ kind: 'step', stepId }];

	if (vs.rows && vs.rows.length > 0) {
		const actionableRows = vs.rows.filter(rowHasActionable);
		if (actionableRows.length !== 1) return { frames };

		const row = actionableRows[0]!;
		frames.push({ kind: 'row', stepId, rowId: row.row.id });

		const tasks = actionableTaskSubs(row.substeps);
		if (tasks.length !== 1) return { frames };

		const ref = seededRefFromSub(tasks[0]!);
		if (!ref) return { frames };
		frames.push({ kind: 'task', address: ref.address });
		return { frames, select: ref };
	}

	const tasks = actionableTaskSubs(vs.substeps ?? []);
	if (tasks.length !== 1) return { frames };

	const ref = seededRefFromSub(tasks[0]!);
	if (!ref) return { frames };
	frames.push({ kind: 'task', address: ref.address });
	return { frames, select: ref };
}

import { createContext } from 'svelte';

import {
	normalizeTaskAddress,
	type TaskAddress
} from '../task-address.js';
import type { TimelineView } from '../timeline/types.js';
import {
	focusMatchesAddress,
	parseTaskHref,
	type BoardTaskFocus
} from './board-url.js';
import type { VisibleStep } from './board-timeline-model.svelte.js';

export type NavFrame =
	| { kind: 'step'; stepId: string }
	| { kind: 'row'; stepId: string; rowId: string }
	| { kind: 'task'; address: TaskAddress };

export type NavState = { frames: NavFrame[] };

export type NavEvent =
	| { type: 'push'; frame: NavFrame }
	| { type: 'pop' }
	| { type: 'popTo'; index: number }
	| { type: 'restore'; focus: BoardTaskFocus }
	| { type: 'clamp' }
	| { type: 'leaveScope' };

export type NavEffect =
	| { type: 'select'; address: TaskAddress }
	| { type: 'clearSelection' };

export type NavTransitionCtx = {
	view: TimelineView | null;
	visibleSteps?: VisibleStep[] | null;
};

export type NavTransitionResult = {
	state: NavState;
	effects: NavEffect[];
	/** False when a push/restore was refused; state unchanged. */
	ok: boolean;
};

const emptyState = (): NavState => ({ frames: [] });

function topOf(state: NavState): NavFrame | undefined {
	return state.frames[state.frames.length - 1];
}

function hadTask(frames: NavFrame[]): boolean {
	return frames.some((f) => f.kind === 'task');
}

function addressEquals(a: TaskAddress, b: TaskAddress): boolean {
	return (
		a.jobId === b.jobId &&
		a.taskId === b.taskId &&
		a.jobInstanceId === b.jobInstanceId &&
		a.provisionalJob === b.provisionalJob
	);
}

function findStep(view: TimelineView, stepId: string) {
	return view.steps.find((s) => s.stepId === stepId);
}

/** Locate focus in the timeline outline: step → optional row → address. */
export function locateFocusInView(
	view: TimelineView,
	focus: BoardTaskFocus
): { stepId: string; rowId?: string; address: TaskAddress } | null {
	for (const step of view.steps) {
		const rows = step.rows ?? [];
		if (rows.length > 0) {
			for (const row of rows) {
				for (const sub of row.substeps) {
					if (!sub.href) continue;
					const parsed = parseTaskHref(sub.href, view.stream, view.instance);
					if (!parsed) continue;
					if (focusMatchesAddress(focus, parsed.address)) {
						return {
							stepId: step.stepId,
							rowId: row.id,
							address: parsed.address
						};
					}
				}
			}
			continue;
		}
		for (const sub of step.substeps ?? []) {
			if (!sub.href) continue;
			const parsed = parseTaskHref(sub.href, view.stream, view.instance);
			if (!parsed) continue;
			if (focusMatchesAddress(focus, parsed.address)) {
				return { stepId: step.stepId, address: parsed.address };
			}
		}
	}
	return null;
}

function taskOwnedByFrame(
	view: TimelineView,
	frame: NavFrame,
	address: TaskAddress
): boolean {
	if (frame.kind === 'task') return false;
	const step = findStep(view, frame.stepId);
	if (!step) return false;

	if (frame.kind === 'row') {
		const row = (step.rows ?? []).find((r) => r.id === frame.rowId);
		if (!row) return false;
		return row.substeps.some((sub) => {
			if (!sub.href) return false;
			const parsed = parseTaskHref(sub.href, view.stream, view.instance);
			return parsed != null && addressEquals(parsed.address, address);
		});
	}

	// Flat step only — steps with rows require a row frame first.
	if ((step.rows ?? []).length > 0) return false;
	return (step.substeps ?? []).some((sub) => {
		if (!sub.href) return false;
		const parsed = parseTaskHref(sub.href, view.stream, view.instance);
		return parsed != null && addressEquals(parsed.address, address);
	});
}

function canPush(
	state: NavState,
	frame: NavFrame,
	ctx: NavTransitionCtx
): boolean {
	const view = ctx.view;
	const top = topOf(state);

	if (frame.kind === 'step') {
		return state.frames.length === 0;
	}

	if (frame.kind === 'row') {
		if (!view || !top || top.kind !== 'step') return false;
		if (top.stepId !== frame.stepId) return false;
		const step = findStep(view, frame.stepId);
		if (!step) return false;
		const rows = step.rows ?? [];
		if (rows.length === 0) return false;
		return rows.some((r) => r.id === frame.rowId);
	}

	// task
	if (!view || !top || (top.kind !== 'step' && top.kind !== 'row')) return false;
	const addr = normalizeTaskAddress(frame.address);
	return taskOwnedByFrame(view, top, addr);
}

function frameInProjection(frame: NavFrame, visible: VisibleStep[]): boolean {
	switch (frame.kind) {
		case 'step':
			return visible.some((v) => v.step.stepId === frame.stepId);
		case 'row':
			return visible.some(
				(v) =>
					v.step.stepId === frame.stepId &&
					(v.rows ?? []).some((r) => r.row.id === frame.rowId)
			);
		case 'task':
			return visible.some((v) => {
				const subs = v.rows
					? v.rows.flatMap((r) => r.substeps)
					: (v.substeps ?? []);
				return subs.some(
					(s) => s.address != null && addressEquals(s.address, frame.address)
				);
			});
	}
}

function refuse(state: NavState): NavTransitionResult {
	return { state, effects: [], ok: false };
}

function ok(state: NavState, effects: NavEffect[] = []): NavTransitionResult {
	return { state, effects, ok: true };
}

/**
 * Pure board nav stack transition.
 * Illegal push/restore returns the same state, empty effects, and `ok: false`.
 */
export function transition(
	state: NavState,
	event: NavEvent,
	ctx: NavTransitionCtx
): NavTransitionResult {
	switch (event.type) {
		case 'push': {
			if (!canPush(state, event.frame, ctx)) return refuse(state);
			const frame =
				event.frame.kind === 'task'
					? { kind: 'task' as const, address: normalizeTaskAddress(event.frame.address) }
					: event.frame;
			const next: NavState = { frames: [...state.frames, frame] };
			const effects: NavEffect[] =
				frame.kind === 'task' ? [{ type: 'select', address: frame.address }] : [];
			return ok(next, effects);
		}

		case 'pop': {
			if (state.frames.length === 0) return ok(state);
			const removed = topOf(state)!;
			const next: NavState = { frames: state.frames.slice(0, -1) };
			const effects: NavEffect[] =
				removed.kind === 'task' ? [{ type: 'clearSelection' }] : [];
			return ok(next, effects);
		}

		case 'popTo': {
			const target = event.index;
			if (target < -1) return refuse(state);
			if (target >= state.frames.length - 1) {
				// Already at or shallower than requested top — no-op when equal/deeper.
				if (target === state.frames.length - 1 || state.frames.length === 0) {
					return ok(state);
				}
				return refuse(state);
			}
			const nextFrames =
				target < 0 ? [] : state.frames.slice(0, target + 1);
			const removed = state.frames.slice(nextFrames.length);
			const effects: NavEffect[] = hadTask(removed)
				? [{ type: 'clearSelection' }]
				: [];
			return ok({ frames: nextFrames }, effects);
		}

		case 'restore': {
			const view = ctx.view;
			if (!view) return refuse(state);
			const loc = locateFocusInView(view, event.focus);
			if (!loc) return refuse(state);
			const frames: NavFrame[] = [{ kind: 'step', stepId: loc.stepId }];
			if (loc.rowId != null) {
				frames.push({ kind: 'row', stepId: loc.stepId, rowId: loc.rowId });
			}
			frames.push({ kind: 'task', address: loc.address });
			return ok({ frames }, [{ type: 'select', address: loc.address }]);
		}

		case 'clamp': {
			const visible = ctx.visibleSteps;
			if (!visible) return ok(state);
			let frames = state.frames;
			const effects: NavEffect[] = [];
			while (frames.length > 0 && !frameInProjection(frames[frames.length - 1]!, visible)) {
				const removed = frames[frames.length - 1]!;
				frames = frames.slice(0, -1);
				if (removed.kind === 'task') {
					effects.push({ type: 'clearSelection' });
				}
			}
			if (frames === state.frames) return ok(state, effects);
			return ok({ frames }, effects);
		}

		case 'leaveScope': {
			const effects: NavEffect[] = hadTask(state.frames)
				? [{ type: 'clearSelection' }]
				: [];
			return ok(emptyState(), effects);
		}
	}
}

export type NavMain = NavFrame | 'stream';

/**
 * Host deep-link gate vs stack: Worklist rejects done/recap Tasks for form mount,
 * but the timeline outline already authorizes viewing them. Only clearSelection /
 * leaveScope when the address is absent from the outline (true orphan / unauthorized).
 */
export function deepLinkGateClearsStack(
	gateKind: string,
	addressOnTimeline: boolean
): boolean {
	if (gateKind === 'task') return false;
	if (addressOnTimeline) return false;
	return true;
}

/**
 * Reactive shell over {@link transition}. Host applies returned effects
 * (select / clearSelection) against BoardTimelineModel — this stack does not.
 */
export class BoardNavStack {
	#view = $state.raw<TimelineView | null>(null);
	#visibleSteps = $state.raw<VisibleStep[] | null>(null);

	state = $state.raw<NavState>(emptyState());

	get main(): NavMain {
		return topOf(this.state) ?? 'stream';
	}

	get bars(): NavFrame[] {
		return this.state.frames;
	}

	setView(view: TimelineView | null): void {
		this.#view = view;
	}

	setVisibleSteps(steps: VisibleStep[] | null): void {
		this.#visibleSteps = steps;
	}

	dispatch(event: NavEvent): NavTransitionResult {
		const result = transition(this.state, event, {
			view: this.#view,
			visibleSteps: this.#visibleSteps
		});
		this.state = result.state;
		return result;
	}
}

export const [getBoardNavStack, setBoardNavStack] = createContext<BoardNavStack>();

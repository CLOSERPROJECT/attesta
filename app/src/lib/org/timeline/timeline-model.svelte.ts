import { createContext } from 'svelte';
import { SvelteSet } from 'svelte/reactivity';

import { normalizeJobInstanceId, taskAddressKey, type TaskAddress } from '../task-address.js';
import { outlineLetter } from './outline-label.js';
import type { TimelineRow, TimelineStep, TimelineSubstep, TimelineView } from './types.js';
import {
	addressFromTimelineTask,
	timelineTaskFromAddress,
	focusMatchesAddress,
	parseTaskHref,
	type TimelineTaskFocus
} from './timeline-url.js';
import {
	TimelineEmbedOpen,
	timelineEmbedOpen,
	embedBodyKey,
	type EmbedSeed
} from './timeline-embed-open.svelte.js';
import { TimelineJustCompleted, timelineJustCompleted } from './timeline-just-completed.svelte.js';
import { TimelineRowAppeared } from './timeline-row-appeared.svelte.js';
import { isActNow } from './timeline-chrome.js';
import {
	defaultShowAllForStatus,
	timelinePresentation,
	type TimelinePresentation
} from './timeline-presentation.js';
import { timelineRowIds } from './timeline-row-ids.js';

/** Actionable timeline card with optional `?seed.*` from its href. */
export type SeededTaskRef = {
	address: TaskAddress;
	seed: EmbedSeed;
};

function seedEquals(a: EmbedSeed, b: EmbedSeed): boolean {
	const ak = Object.keys(a).filter(Boolean).sort();
	const bk = Object.keys(b).filter(Boolean).sort();
	if (ak.length !== bk.length) return false;
	return ak.every((k, i) => k === bk[i] && a[k] === b[k]);
}

export type VisibleSub = {
	sub: TimelineSubstep;
	mark: string;
	address: TaskAddress | null;
};

export type VisibleRow = {
	row: TimelineRow;
	mark: string;
	substeps: VisibleSub[];
};

export type VisibleStep = {
	step: TimelineStep;
	mark: string;
	rows?: VisibleRow[];
	substeps?: VisibleSub[];
};

export type TimelineShowFilter = {
	showAll: boolean;
	focus?: TimelineTaskFocus | null;
	stream?: string;
	instance?: string;
	/** Session-sticky just-completed matcher (pin store or test double). */
	justCompleted?: { has(addr: TaskAddress): boolean } | null;
};

function walkSubsteps(view: TimelineView): TimelineSubstep[] {
	const out: TimelineSubstep[] = [];
	for (const step of view.steps) {
		for (const sub of step.substeps ?? []) {
			out.push(sub);
		}
		for (const row of step.rows ?? []) {
			for (const sub of row.substeps) {
				out.push(sub);
			}
		}
	}
	return out;
}

export type ActNowOpenIndex = {
	/** An open `todo` body exists: gates the page header fade. */
	pageActNowOpen: boolean;
	/** Steps and rows holding that substep; their headers stay lit. */
	stepIds: readonly string[];
	rowIds: readonly string[];
};

export function actNowOpenIndex(
	view: TimelineView | null,
	opts: {
		stream: string;
		instance: string;
		isBodyOpen: (addr: TaskAddress, seed?: EmbedSeed) => boolean;
	}
): ActNowOpenIndex {
	if (!view) return { pageActNowOpen: false, stepIds: [], rowIds: [] };
	const open = new SvelteSet<TimelineSubstep>();
	for (const sub of walkSubsteps(view)) {
		if (!isActNow(sub.status) || !sub.href) continue;
		const parsed = parseTaskHref(sub.href, opts.stream, opts.instance);
		if (parsed && opts.isBodyOpen(parsed.address, parsed.seed)) open.add(sub);
	}
	const stepIds: string[] = [];
	const rowIds: string[] = [];
	for (const step of view.steps) {
		const rowHits = (step.rows ?? []).filter((row) => row.substeps.some((s) => open.has(s)));
		for (const row of rowHits) rowIds.push(row.id);
		if (rowHits.length > 0 || (step.substeps ?? []).some((s) => open.has(s))) {
			stepIds.push(step.stepId);
		}
	}
	return { pageActNowOpen: open.size > 0, stepIds, rowIds };
}

function addressKey(addr: TaskAddress): string {
	return `${addr.jobId}|${addr.jobInstanceId}|${addr.taskId}|${addr.provisionalJob}`;
}

function focusEquals(a: TimelineTaskFocus | null, b: TimelineTaskFocus | null): boolean {
	if (a == null || b == null) return a === b;
	return (
		a.jobId === b.jobId &&
		a.taskId === b.taskId &&
		// The URL spells a provisional instance `new`; an address leaves it empty.
		normalizeJobInstanceId(a.jobInstanceId) === normalizeJobInstanceId(b.jobInstanceId)
	);
}

/**
 * Org-actionable cards with seed (provisional Start rows stay distinct).
 * Form preload still uses {@link actionableAddressesFromTimeline} (address dedupe).
 */
export function actionableSeededRefsFromTimeline(
	view: TimelineView,
	_opts: { showAll?: boolean } = {}
): SeededTaskRef[] {
	const out: SeededTaskRef[] = [];
	const seen = new SvelteSet<string>();
	for (const sub of walkSubsteps(view)) {
		if (!sub.orgActionable || !sub.href) continue;
		const parsed = parseTaskHref(sub.href, view.stream, view.instance);
		if (!parsed) continue;
		const key = embedBodyKey(parsed.address, parsed.seed);
		if (seen.has(key)) continue;
		seen.add(key);
		out.push({ address: parsed.address, seed: parsed.seed });
	}
	return out;
}

/**
 * Forms an instance timeline shows: every actionable card, plus the forms an open
 * body can only read: a blocked Task's preview, and a focused Task without a card.
 */
export function formRefsFromTimeline(
	view: TimelineView,
	open: { isBodyOpen: (addr: TaskAddress, seed: EmbedSeed) => boolean; orphan: TaskAddress | null }
): SeededTaskRef[] {
	const out = actionableSeededRefsFromTimeline(view);
	for (const sub of walkSubsteps(view)) {
		if (sub.orgActionable || sub.status !== 'upcoming' || !sub.href) continue;
		const ref = parseTaskHref(sub.href, view.stream, view.instance);
		if (ref && open.isBodyOpen(ref.address, ref.seed)) out.push(ref);
	}
	if (open.orphan) out.push({ address: open.orphan, seed: {} });
	return out;
}

/** Org-actionable Task addresses from the timeline projection (optional Show-all). */
export function actionableAddressesFromTimeline(
	view: TimelineView,
	_opts: { showAll?: boolean } = {}
): TaskAddress[] {
	const out: TaskAddress[] = [];
	const seen = new SvelteSet<string>();
	for (const sub of walkSubsteps(view)) {
		if (!sub.orgActionable || !sub.href) continue;
		const parsed = parseTaskHref(sub.href, view.stream, view.instance);
		if (!parsed) continue;
		const key = addressKey(parsed.address);
		if (seen.has(key)) continue;
		seen.add(key);
		out.push(parsed.address);
	}
	return out;
}

/** Addresses that need progressive task-recap preload (many and/or known submissions). */
export function recapAddressesFromTimeline(view: TimelineView): TaskAddress[] {
	const out: TaskAddress[] = [];
	const seen = new SvelteSet<string>();
	for (const sub of walkSubsteps(view)) {
		if (!sub.href) continue;
		const hasMany = Boolean(sub.submitMany);
		const hasSubs = (sub.submissions?.length ?? 0) > 0;
		if (!hasMany && !hasSubs) continue;
		const parsed = parseTaskHref(sub.href, view.stream, view.instance);
		// Provisional /new has no Submission address — task-recap 404s.
		if (!parsed || parsed.address.provisionalJob) continue;
		const key = taskAddressKey(parsed.address);
		if (seen.has(key)) continue;
		seen.add(key);
		out.push(parsed.address);
	}
	return out;
}

export function firstActionableAddress(view: TimelineView): TaskAddress | null {
	return actionableAddressesFromTimeline(view)[0] ?? null;
}

/** Auto-open candidate: exactly one actionable card (seed-distinct). */
export function soleActionableSeededRef(view: TimelineView): SeededTaskRef | null {
	const refs = actionableSeededRefsFromTimeline(view);
	return refs.length === 1 ? refs[0]! : null;
}

/** Auto-open candidate: only when the timeline has exactly one actionable Task. */
export function soleActionableAddress(view: TimelineView): TaskAddress | null {
	return soleActionableSeededRef(view)?.address ?? null;
}

/**
 * Whether a substep card belongs on the timeline.
 * Default filter is forMyRole (any status); orgActionable is act-now / auto-open only.
 * Focus + justCompleted pin deep-links and post-commit cards outside the role filter.
 */
export function timelineSubstepShown(sub: TimelineSubstep, opts: TimelineShowFilter): boolean {
	if (opts.showAll) return true;
	if (sub.forMyRole) return true;
	if (!sub.href || opts.stream == null) return false;
	// Instance-aware only — substepId is jobId.taskId and collides across lot rows.
	const parsed = parseTaskHref(sub.href, opts.stream, opts.instance ?? '');
	if (!parsed) return false;
	if (opts.focus && focusMatchesAddress(opts.focus, parsed.address)) {
		return true;
	}
	return opts.justCompleted?.has(parsed.address) === true;
}

/** True when the timeline already has a card for this Task (instance-scoped). */
export function addressVisibleOnTimeline(view: TimelineView, addr: TaskAddress): boolean {
	for (const sub of walkSubsteps(view)) {
		if (!sub.href) continue;
		const parsed = parseTaskHref(sub.href, view.stream, view.instance);
		if (
			parsed &&
			parsed.address.jobId === addr.jobId &&
			parsed.address.taskId === addr.taskId &&
			parsed.address.jobInstanceId === addr.jobInstanceId
		) {
			return true;
		}
	}
	return false;
}

function parseSubAddress(
	sub: TimelineSubstep,
	stream: string,
	instance: string
): TaskAddress | null {
	if (!sub.href) return null;
	return parseTaskHref(sub.href, stream, instance)?.address ?? null;
}

/** Project the filtered outline with marks keyed to original indices (stable). */
export function projectVisibleSteps(view: TimelineView, opts: TimelineShowFilter): VisibleStep[] {
	const stream = opts.stream ?? view.stream;
	const instance = opts.instance ?? view.instance;
	const out: VisibleStep[] = [];

	for (const step of view.steps) {
		const stepMark = step.stepId;
		const rows = step.rows ?? [];
		if (rows.length > 0) {
			const visibleRows: VisibleRow[] = [];
			for (let i = 0; i < rows.length; i++) {
				const row = rows[i]!;
				const rowMark = `${stepMark}${outlineLetter(i)}`;
				const substeps: VisibleSub[] = [];
				for (let j = 0; j < row.substeps.length; j++) {
					const sub = row.substeps[j]!;
					if (!timelineSubstepShown(sub, opts)) continue;
					substeps.push({
						sub,
						mark: `${rowMark}.${j + 1}`,
						address: parseSubAddress(sub, stream, instance)
					});
				}
				if (substeps.length === 0) continue;
				visibleRows.push({ row, mark: rowMark, substeps });
			}
			if (visibleRows.length === 0) continue;
			out.push({ step, mark: stepMark, rows: visibleRows });
			continue;
		}

		const subs = step.substeps ?? [];
		const substeps: VisibleSub[] = [];
		for (let i = 0; i < subs.length; i++) {
			const sub = subs[i]!;
			if (!timelineSubstepShown(sub, opts)) continue;
			substeps.push({
				sub,
				mark: `${stepMark}.${i + 1}`,
				address: parseSubAddress(sub, stream, instance)
			});
		}
		if (substeps.length === 0) continue;
		out.push({ step, mark: stepMark, substeps });
	}

	return out;
}

export type TimelineModelOptions = {
	syncUrl: (focus: TimelineTaskFocus | null) => void;
	embedOpen?: TimelineEmbedOpen;
	justCompleted?: TimelineJustCompleted;
	rowAppeared?: TimelineRowAppeared;
};

/**
 * Timeline visibility + selection + embed-open policy.
 * Identity is TaskAddress / TimelineTaskFocus only — never substepId alone.
 * Nest collapse stays outside this module.
 */
export class TimelineModel {
	#syncUrl: (focus: TimelineTaskFocus | null) => void;
	#embed: TimelineEmbedOpen;
	#justCompleted: TimelineJustCompleted;
	#rowAppeared: TimelineRowAppeared;

	#actNowOpen = $derived.by(() => {
		void this.#embed.opened;
		return actNowOpenIndex(this.view, {
			stream: this.stream,
			instance: this.instance,
			isBodyOpen: (addr, seed) => this.#embed.isOpen(addr, seed)
		});
	});

	view = $state.raw<TimelineView | null>(null);
	showAll = $state(false);
	stream = $state('');
	instance = $state('');
	selection = $state.raw<TimelineTaskFocus | null>(null);
	/** Seed bag for the current selection (provisional accordion isolation). */
	selectionSeed = $state.raw<EmbedSeed>({});
	/** Once per scope: done views default Show-all on without overriding a later user choice. */
	#doneShowAllDefaulted = false;

	constructor(opts: TimelineModelOptions) {
		this.#syncUrl = opts.syncUrl;
		this.#embed = opts.embedOpen ?? timelineEmbedOpen;
		this.#justCompleted = opts.justCompleted ?? timelineJustCompleted;
		this.#rowAppeared = opts.rowAppeared ?? new TimelineRowAppeared();
	}

	get ended(): boolean {
		return this.view?.outcome != null;
	}

	get presentation(): TimelinePresentation {
		return timelinePresentation(this.view?.status, this.showAll);
	}

	get visibleSteps(): VisibleStep[] {
		const view = this.view;
		if (!view) return [];
		void this.#justCompleted.get();
		return projectVisibleSteps(view, {
			showAll: this.presentation.projectAll,
			focus: this.selection,
			stream: this.stream || view.stream,
			instance: this.instance || view.instance,
			justCompleted: this.#justCompleted
		});
	}

	get actionableAddresses(): TaskAddress[] {
		const view = this.view;
		if (!view) return [];
		return actionableAddressesFromTimeline(view, { showAll: this.presentation.projectAll });
	}

	get soleActionable(): TaskAddress | null {
		const view = this.view;
		if (!view) return null;
		return soleActionableAddress(view);
	}

	/** Role-filter empty: no forMyRole / focus / pin cards when not projectAll. */
	get isEmpty(): boolean {
		if (this.presentation.projectAll) return false;
		if (!this.view) return false;
		return this.visibleSteps.length === 0;
	}

	pinJustCompleted(addr: TaskAddress, submissionId?: string): void {
		this.#justCompleted.pin(addr, submissionId);
	}

	clearJustCompleted(): void {
		this.#justCompleted.clear();
	}

	isSelected(addr: TaskAddress, seed?: EmbedSeed): boolean {
		if (!focusMatchesAddress(this.selection, addr)) return false;
		if (!seed || Object.keys(seed).filter(Boolean).length === 0) return true;
		if (Object.keys(this.selectionSeed).filter(Boolean).length === 0) return true;
		return seedEquals(this.selectionSeed, seed);
	}

	isBodyOpen(addr: TaskAddress, seed?: EmbedSeed): boolean {
		void this.#embed.opened;
		return this.#embed.isOpen(addr, seed);
	}

	/** Reassigned on every open or close. */
	get openBodies(): Record<string, true> {
		return this.#embed.opened;
	}

	/** True when any embed substep body is open (page chrome: data-substep-open). */
	get hasOpenSubstepBody(): boolean {
		void this.#embed.opened;
		return Object.keys(this.#embed.opened).length > 0;
	}

	/** Open `todo` bodies for the page fade gate and lit ancestors. */
	get actNowOpen(): ActNowOpenIndex {
		return this.#actNowOpen;
	}

	addressVisible(addr: TaskAddress): boolean {
		const view = this.view;
		if (!view) return false;
		return addressVisibleOnTimeline(view, addr);
	}

	/** Focused Task with no timeline card (e.g. provisional Can start). */
	get orphanFocus(): TaskAddress | null {
		const focus = this.selection;
		if (!focus) return null;
		const addr = addressFromTimelineTask(this.stream, this.instance, focus);
		// An ended instance mounts no form, so a Task without a card has nothing to show.
		if (this.ended || this.addressVisible(addr)) return null;
		return addr;
	}

	setView(view: TimelineView | null, opts?: { quietAppear?: boolean }): void {
		this.view = view;
		// Null clears paint only — do not seed an empty seen set (failed load →
		// next successful view would false-flash every nest row).
		if (view == null) return;
		this.#rowAppeared.noticeIds(timelineRowIds(view), { quiet: opts?.quietAppear });
		// Presentation law seeds Show-all once per scope; failed load / SSE keep the choice.
		if (!this.#doneShowAllDefaulted && defaultShowAllForStatus(view.status)) {
			this.showAll = true;
			this.#doneShowAllDefaulted = true;
		}
	}

	setShowAll(v: boolean): void {
		this.showAll = v;
	}

	setScope(stream: string, instance: string): void {
		if (this.stream !== stream || this.instance !== instance) {
			this.#rowAppeared.reset();
			this.showAll = false;
			this.#doneShowAllDefaulted = false;
		}
		this.stream = stream;
		this.instance = instance;
	}

	/** SSE / reload: nest row newly present in the DTO (attention chrome). */
	isRowJustAppeared(rowId: string): boolean {
		return this.#rowAppeared.has(rowId);
	}

	clearRowAppeared(rowId: string): void {
		this.#rowAppeared.clear(rowId);
	}

	select(addr: TaskAddress, seed: EmbedSeed = {}): void {
		const next = timelineTaskFromAddress(addr);
		this.#justCompleted.onFocusChange(next, this.stream, this.instance);
		this.selection = next;
		this.selectionSeed = { ...seed };
		this.#syncUrl(next);
		this.#embed.setOpen(addr, true, seed);
	}

	clearSelection(): void {
		this.#justCompleted.onFocusChange(null, this.stream, this.instance);
		this.selection = null;
		this.selectionSeed = {};
		this.#syncUrl(null);
	}

	/**
	 * URL deep-link: adopt selection from `?task=`.
	 * Opens the body only when the focus *changes* — re-running the URL sync
	 * must not undo a user collapse while the same `?task=` stays in the bar.
	 * URL has no seed, so provisional multi-lot rows stay closed until clicked.
	 */
	setFocusFromUrl(focus: TimelineTaskFocus): void {
		const unchanged = focusEquals(this.selection, focus);
		this.#justCompleted.onFocusChange(focus, this.stream, this.instance);
		this.selection = focus;
		if (!unchanged) this.selectionSeed = {};
		this.#syncUrl(focus);
		if (unchanged) return;
		const addr = addressFromTimelineTask(this.stream, this.instance, focus);
		this.#embed.setOpen(addr, true);
	}

	setBodyOpen(addr: TaskAddress, open: boolean, seed?: EmbedSeed): void {
		this.#embed.setOpen(addr, open, seed);
	}

	toggleBody(addr: TaskAddress, seed?: EmbedSeed): boolean {
		return this.#embed.toggle(addr, seed);
	}

	/**
	 * Closing a branch collapses descendant leaf embeds so page act-now fade clears
	 * (open bodies must not stay live under a collapsed step/row).
	 */
	closeLeavesUnder(subs: Iterable<TimelineSubstep>): void {
		const addrs: TaskAddress[] = [];
		for (const sub of subs) {
			if (!sub.href) continue;
			const parsed = parseTaskHref(sub.href, this.stream, this.instance);
			if (parsed) addrs.push(parsed.address);
		}
		this.#embed.closeAll(addrs);
	}

	collapseAllBodies(): void {
		// Every open embed — not only orgActionable. Preview leaves are locked
		// (orgActionable false) but still expand for form reading.
		this.#embed.clear();
	}

	/**
	 * Bare load policy: sole actionable → select+open; many → no selection.
	 * Caller must skip when URL already carries focus.
	 */
	applyLoadPolicy(): void {
		const view = this.view;
		if (!view) return;
		const sole = soleActionableSeededRef(view);
		if (sole) this.select(sole.address, sole.seed);
	}
}

export const [getTimelineModel, setTimelineModel] = createContext<TimelineModel>();

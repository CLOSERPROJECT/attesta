import type { FailureValidationResult } from '@sjsf/form';
import { untrack } from 'svelte';

import * as m from '#lib/paraglide/messages.js';

import type {
	ChromeDataReportSectionDisplay,
	ChromeDisplay,
	ChromeRecapRowDisplay
} from './chrome-context.js';
import { isChromeTone } from './chrome-tone.js';
import { evaluateSafe, formatJsonataError } from './jsonata-safe.js';
import type { OperatorIdentity } from './operator-identity.js';
import type { ChromeDataReport, TaskFormPlan } from './task-form-plan.js';
import type { NumberPreview } from './task-form-bundle.js';

export type LiveTaskFormPorts = {
	getValue: () => Record<string, unknown>;
	setValue: (next: Record<string, unknown>) => void;
	/** First sync tick — OrgSession.seedDraft (non-dirty); later edits use setValue. */
	seedValue: (next: Record<string, unknown>) => void;
	/** JSONata `$domain` binding (readonly / derived) — may be a thin projection. */
	getDomain: () => unknown;
	getCatalogs?: () => unknown;
	/** Server `bindings.chromeDisplay` bag for `kind: dataReport` (Load/Commit only). */
	getChromeDisplayBag?: () => Record<string, unknown> | undefined;
	getInstance?: () => unknown;
	/** Plant day (`$today`) from the bundle bindings; undefined leaves it unbound. */
	getToday?: () => string | undefined;
	/** Counters behind `$next.<kind>`; undefined leaves `$next` unbound. */
	getNumbering?: () => Record<string, NumberPreview> | undefined;
	/** Chrome eval `$operator` — not readyWhen. */
	getOperator?: () => OperatorIdentity | undefined;
	onSubmit?: (value: Record<string, unknown>) => void | Promise<void>;
	onSubmitError?: (result: FailureValidationResult) => void;
};

const EMPTY_DISPLAY: ChromeDisplay = { value: null, error: null };

/** Stringify chrome expr results for readonly (display-only). */
export function formatChromeEvalValue(value: unknown): ChromeDisplay {
	if (value === undefined || (typeof value === 'number' && !Number.isFinite(value))) {
		return { value: null, error: m.chrome_failed() };
	}
	return { value: value == null ? null : String(value), error: null };
}

function chromeBindings(
	domain: unknown,
	catalogs: unknown | undefined,
	instance: unknown | undefined,
	operator: OperatorIdentity | undefined,
	today: string | undefined,
	next: Record<string, number> | undefined
): Record<string, unknown> {
	const bindings: Record<string, unknown> = { domain };
	if (today !== undefined) {
		bindings.today = today;
	}
	if (next !== undefined) {
		bindings.next = next;
	}
	if (catalogs !== undefined) {
		bindings.catalogs = catalogs;
	}
	if (instance !== undefined) {
		bindings.instance = instance;
	}
	if (operator !== undefined) {
		bindings.operator = operator;
	}
	return bindings;
}

export async function evaluateChromeEntry(
	expr: string,
	sealableDraft: Record<string, unknown>,
	domain: unknown,
	instance: unknown | undefined,
	operator?: OperatorIdentity,
	catalogs?: unknown,
	today?: string,
	next?: Record<string, number>
): Promise<ChromeDisplay> {
	const result = await evaluateSafe(
		expr,
		sealableDraft,
		chromeBindings(domain, catalogs, instance, operator, today, next)
	);
	if (!result.ok) {
		return { value: null, error: formatJsonataError(result.error) };
	}
	return formatChromeEvalValue(result.value);
}

/**
 * `$next.<kind>`: the number the draft's mint would take today. Display-only: it reserves
 * nothing, so the Commit may get a later number. The bucket reads the draft's fields of the
 * same name, so a draft without them previews the first number of an empty-looking bucket.
 */
export async function previewNextNumbers(
	numbering: Record<string, NumberPreview> | undefined,
	draft: Record<string, unknown>,
	today: string | undefined
): Promise<Record<string, number> | undefined> {
	if (numbering === undefined || today === undefined) return undefined;
	const next: Record<string, number> = {};
	for (const [kind, preview] of Object.entries(numbering)) {
		let bucket = '';
		if (preview.bucket) {
			const got = await evaluateSafe(preview.bucket, draft, { day: today });
			if (!got.ok || typeof got.value !== 'string' || got.value === '') continue;
			bucket = got.value;
		}
		const last = Object.hasOwn(preview.last, bucket) ? preview.last[bucket]! : 0;
		next[kind] = last + 1;
	}
	return next;
}

function normalizeRow(raw: unknown): ChromeRecapRowDisplay | null {
	if (raw == null || typeof raw !== 'object' || Array.isArray(raw)) return null;
	const rec = raw as Record<string, unknown>;
	if (typeof rec.label !== 'string') return null;
	return {
		label: rec.label,
		value: rec.value == null ? null : String(rec.value),
		error: rec.error == null ? null : String(rec.error),
		tone: isChromeTone(rec.tone) ? rec.tone : null
	};
}

function normalizeSection(raw: unknown): ChromeDataReportSectionDisplay | null {
	if (raw == null || typeof raw !== 'object' || Array.isArray(raw)) return null;
	const rec = raw as Record<string, unknown>;
	if (typeof rec.id !== 'string') return null;
	const secondary =
		Array.isArray(rec.secondaryIds) && rec.secondaryIds.every((id) => typeof id === 'string')
			? (rec.secondaryIds as string[])
			: undefined;
	const rows = Array.isArray(rec.rows)
		? rec.rows.map(normalizeRow).filter((row): row is ChromeRecapRowDisplay => row != null)
		: undefined;
	return {
		id: rec.id,
		...(secondary !== undefined ? { secondaryIds: secondary } : {}),
		...(rows !== undefined ? { rows } : {})
	};
}

/** Paint-only: map server `chromeDisplay[fieldId]` DTO → ChromeDisplay. */
export function displayFromChromeDisplayBag(
	bag: Record<string, unknown> | undefined,
	entry: ChromeDataReport
): ChromeDisplay {
	const fallbackTitle = entry.title ?? null;
	const raw = bag?.[entry.id];
	if (raw == null || typeof raw !== 'object' || Array.isArray(raw)) {
		return {
			value: null,
			error: m.chrome_display_missing(),
			title: fallbackTitle,
			sections: []
		};
	}
	const rec = raw as Record<string, unknown>;
	const sections = Array.isArray(rec.sections)
		? rec.sections
				.map(normalizeSection)
				.filter((s): s is ChromeDataReportSectionDisplay => s != null)
		: [];
	const rows = Array.isArray(rec.rows)
		? rec.rows.map(normalizeRow).filter((row): row is ChromeRecapRowDisplay => row != null)
		: undefined;
	const title =
		typeof rec.title === 'string' ? rec.title : rec.title === null ? null : fallbackTitle;
	return {
		value: rec.value == null ? null : String(rec.value),
		error: rec.error == null ? null : String(rec.error),
		title,
		...(rows !== undefined ? { rows } : {}),
		sections
	};
}

export type LiveTaskChromeHandle = {
	chromeDisplay: (id: string) => ChromeDisplay;
	whenSettled: () => Promise<void>;
	dispose: () => void;
};

export function startLiveTaskChrome(
	getPlan: () => TaskFormPlan,
	ports: LiveTaskFormPorts
): LiveTaskChromeHandle {
	let displays = $state<Record<string, ChromeDisplay>>({});
	let generation = 0;
	let pending: Promise<void> = Promise.resolve();
	const disposers: (() => void)[] = [];

	const schedule = (): void => {
		const gen = ++generation;
		pending = applyChrome(
			getPlan(),
			ports,
			() => gen === generation,
			(next) => {
				displays = next;
			}
		);
	};

	const stop = $effect.root(() => {
		$effect(() => {
			void getPlan().projectionKey;
			void getPlan().chrome;
			void JSON.stringify(ports.getValue());
			void ports.getDomain();
			void ports.getCatalogs?.();
			void JSON.stringify(ports.getChromeDisplayBag?.() ?? null);
			void ports.getInstance?.();
			void ports.getToday?.();
			void ports.getNumbering?.();
			void ports.getOperator?.();
			schedule();
		});
	});
	disposers.push(stop);
	schedule();

	return {
		chromeDisplay: (id: string) => displays[id] ?? EMPTY_DISPLAY,
		whenSettled: () => pending,
		dispose: () => {
			for (const d of disposers) d();
			disposers.length = 0;
			generation += 1;
		}
	};
}

async function applyChrome(
	plan: TaskFormPlan,
	ports: LiveTaskFormPorts,
	isCurrent: () => boolean,
	commit: (next: Record<string, ChromeDisplay>) => void
): Promise<void> {
	if (plan.chrome.length === 0) {
		commit({});
		return;
	}

	const sealableDraft = untrack(() => plan.sealSubmission(ports.getValue()));
	const domain = untrack(() => ports.getDomain());
	const catalogs = untrack(() => ports.getCatalogs?.());
	const chromeDisplayBag = untrack(() => ports.getChromeDisplayBag?.());
	const instance = untrack(() => ports.getInstance?.());
	const operator = untrack(() => ports.getOperator?.());
	const today = untrack(() => ports.getToday?.());
	const nextNumbers = await previewNextNumbers(
		untrack(() => ports.getNumbering?.()),
		sealableDraft,
		today
	);

	const next: Record<string, ChromeDisplay> = {};
	for (const entry of plan.chrome) {
		if (!isCurrent()) return;
		if (entry.kind === 'dataReport') {
			next[entry.id] = displayFromChromeDisplayBag(chromeDisplayBag, entry);
		} else if (entry.kind === 'readonly') {
			next[entry.id] = await evaluateChromeEntry(
				entry.expr,
				sealableDraft,
				domain,
				instance,
				operator,
				catalogs,
				today,
				nextNumbers
			);
		}
	}
	if (!isCurrent()) return;
	commit(next);
}

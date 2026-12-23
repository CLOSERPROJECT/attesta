import { untrack } from 'svelte';

import * as m from '#lib/paraglide/messages.js';

import type {
	ChromeDataReportSectionDisplay,
	ChromeDisplay,
	ChromeRecapRowDisplay
} from './chrome-context.js';
import { formatFactValue, recapBoolAriaLabel as formatBool } from '../worklist-overview.js';
import { isChromeTone } from './chrome-tone.js';
import type { PassportStatement } from './passport-statement.js';
import { evaluateSafe, formatJsonataError } from './jsonata-safe.js';
import type { OperatorIdentity } from './operator-identity.js';
import type { SubmitValidationError } from './submit-validation.js';
import type { ChromeServerDisplay, TaskFormPlan } from './task-form-plan.js';

export type LiveTaskFormPorts = {
	getValue: () => Record<string, unknown>;
	setValue: (next: Record<string, unknown>) => void;
	/** First sync tick — OrgSession.seedDraft (non-dirty); later edits use setValue. */
	seedValue: (next: Record<string, unknown>) => void;
	/** JSONata `$domain` binding (readonly / derived) — may be a thin projection. */
	getDomain: () => unknown;
	getCatalogs?: () => unknown;
	/** Server `bindings.chromeDisplay` bag for server-painted kinds (`dataReport`, `measures`; Load/Commit only). */
	getChromeDisplayBag?: () => Record<string, unknown> | undefined;
	getInstance?: () => unknown;
	/** Plant day (`$today`) from the bundle bindings; undefined leaves it unbound. */
	getToday?: () => string | undefined;
	/** Server-peeked `$next.<kind>` → N; undefined leaves `$next` unbound. */
	getNumbering?: () => Record<string, number> | undefined;
	/** Chrome eval `$operator` — not readyWhen. */
	getOperator?: () => OperatorIdentity | undefined;
	onSubmit?: (value: Record<string, unknown>) => void | Promise<void>;
	/** See CreateConfigFormOptions.onSubmitErrors. */
	onSubmitErrors?: (errors: readonly SubmitValidationError[]) => void;
};

const EMPTY_DISPLAY: ChromeDisplay = { value: null, error: null };

function displayText(value: unknown): string | null {
	if (value == null) return null;
	return typeof value === 'object' ? formatFactValue(value) : String(value);
}

/** Stringify chrome expr results for readonly (display-only). */
export function formatChromeEvalValue(value: unknown): ChromeDisplay {
	if (value === undefined || (typeof value === 'number' && !Number.isFinite(value))) {
		return { value: null, error: m.chrome_failed() };
	}
	return { value: displayText(value), error: null };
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

function normalizeRow(raw: unknown): ChromeRecapRowDisplay | null {
	if (raw == null || typeof raw !== 'object' || Array.isArray(raw)) return null;
	const rec = raw as Record<string, unknown>;
	if (typeof rec.label !== 'string') return null;
	return {
		label: rec.label,
		value: typeof rec.value === 'boolean' ? formatBool(rec.value) : displayText(rec.value),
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
	entry: ChromeServerDisplay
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
		value: displayText(rec.value),
		error: rec.error == null ? null : String(rec.error),
		title,
		...(rows !== undefined ? { rows } : {}),
		sections,
		...(Array.isArray(rec.emailLeftOut) ? { emailLeftOut: rec.emailLeftOut.map(String) } : {}),
		...(rec.errorsLeftOut === true ? { errorsLeftOut: true } : {}),
		...(Array.isArray(rec.publicFiles) ? { publicFiles: rec.publicFiles.map(String) } : {}),
		...(Array.isArray(rec.keptFiles) ? { keptFiles: rec.keptFiles.map(String) } : {}),
		...(rec.passport ? { passport: rec.passport as PassportStatement } : {})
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
	const nextNumbers = untrack(() => ports.getNumbering?.());

	const next: Record<string, ChromeDisplay> = {};
	for (const entry of plan.chrome) {
		if (!isCurrent()) return;
		if (entry.kind === 'readonly') {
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
		} else {
			next[entry.id] = displayFromChromeDisplayBag(chromeDisplayBag, entry);
		}
	}
	if (!isCurrent()) return;
	commit(next);
}

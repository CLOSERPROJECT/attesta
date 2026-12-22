import type { Schema, UiSchemaRoot } from '@sjsf/form';
import type { ChromeEntry, TaskFormPlan } from './task-form-plan.js';
import type { DerivedKeyEntry } from './derived-keys.js';
import type { ActingRole } from './acting-role.svelte.js';
import { chromeForSeededFields, lockSeededUiSchema } from './lock-seeded-ui-schema.js';

/** Wire Task form bundle from org Load/Commit. */
export type TaskFormBundle = {
	jobId: string;
	taskId: string;
	jobInstanceId: string;
	/**
	 * Projection-only `$instance.id` scope (reads / enumReads / chrome).
	 * Distinct from `jobInstanceId`: provisional opens keep `jobInstanceId` empty
	 * (Commit `startingNew`) while this carries `seed.<seedField>` when present.
	 */
	projectionSeedId?: string;
	title: string;
	surface: 'live';
	schema: Schema;
	uiSchema: UiSchemaRoot;
	initialData: Record<string, unknown>;
	rowIds?: string[];
	columns?: { id: string; value: string };
	chrome: ChromeEntry[];
	derived?: Record<string, DerivedKeyEntry>;
	chromeFieldIds: string[];
	sealFieldIds: string[];
	projectionKey?: string;
	bindings: Record<string, unknown>;
	/**
	 * Kind → peeked next N for `$next.<kind>` (server PreviewEntityNumber; does not reserve).
	 * Key absent ⇒ Task has no `$next` chrome; key present (even `{}`) ⇒ numbering chrome.
	 */
	numbering?: Record<string, number>;
	/** Roles the person may submit in; sent only when there are several. */
	actingRoles?: ActingRole[];
	/** Tab selector: `field` holds the active option key (hidden); options in catalog order. */
	scope?: { field: string; options: { key: string; label: string; palette?: string }[] };
};

export function bundleMatches(
	bundle: TaskFormBundle | null | undefined,
	jobId: string,
	taskId: string,
	jobInstanceId: string
): bundle is TaskFormBundle {
	return (
		bundle != null &&
		bundle.jobId === jobId &&
		bundle.taskId === taskId &&
		bundle.jobInstanceId === jobInstanceId
	);
}

/** `$domain` kinds the client-evaluated expressions name; null when one reads `$domain` some other way. */
function domainKindsRead(bundle: TaskFormBundle): string[] | null {
	const exprs = [
		...Object.values(bundle.derived ?? {}).map((d) => d.expr),
		...(bundle.chrome ?? []).flatMap((c) => (c.kind === 'readonly' ? [c.expr] : []))
	].join('\n');
	const named = [...exprs.matchAll(/\$domain\s*\.\s*([A-Za-z_]\w*)/g)].map((match) => match[1]!);
	const reads = exprs.match(/\$domain\b/g)?.length ?? 0;
	return named.length === reads ? [...new Set(named)].sort() : null;
}

function formFacts(bundle: TaskFormBundle): string {
	// The role choice sits beside the form and follows the newest bundle without reopening it.
	const { numbering: _numbering, actingRoles: _actingRoles, bindings, ...form } = bundle;
	const { domain, ...bound } = bindings;
	const kinds = domainKindsRead(bundle);
	const bag = (domain ?? {}) as Record<string, unknown>;
	return JSON.stringify([form, bound, kinds ? kinds.map((kind) => bag[kind]) : bag]);
}

/**
 * Whether both bundles give the operator the same form. The bundle carries the
 * whole Open Domain, so any write in the plant changes it: only the kinds this
 * form's own expressions read count. `numbering` is a preview, never a difference.
 */
export function sameTaskForm(a: TaskFormBundle, b: TaskFormBundle): boolean {
	return a === b || formFacts(a) === formFacts(b);
}

/** Lookup one mount payload from the Load/Commit bundle set. */
export function findTaskFormBundle(
	bundles: readonly TaskFormBundle[] | null | undefined,
	jobId: string,
	taskId: string,
	jobInstanceId: string
): TaskFormBundle | null {
	if (!bundles?.length) return null;
	return bundles.find((b) => bundleMatches(b, jobId, taskId, jobInstanceId)) ?? null;
}

export type PlanFromTaskFormBundleOpts = {
	/** Field names seeded for this form open — locked in uiSchema (readonly). */
	seededFields?: readonly string[];
};

/** Frozen FormPlan from a server Task form bundle — no authored+Domain compile. */
export function planFromTaskFormBundle(
	bundle: TaskFormBundle,
	opts: PlanFromTaskFormBundleOpts = {}
): TaskFormPlan {
	const seededFields = opts.seededFields ?? [];
	const seededUiSchema =
		seededFields.length > 0 ? lockSeededUiSchema(bundle.uiSchema, seededFields) : bundle.uiSchema;
	const uiSchema = bundle.scope
		? lockSeededUiSchema(seededUiSchema, [bundle.scope.field], 'hiddenField')
		: seededUiSchema;
	const chrome =
		seededFields.length > 0
			? chromeForSeededFields(seededFields, bundle.chrome ?? [])
			: (bundle.chrome ?? []);
	const baseKey = bundle.projectionKey ?? '';
	const seedKey =
		seededFields.length > 0 ? `${baseKey}#seed:${[...seededFields].sort().join(',')}` : baseKey;
	const projectionKey = bundle.scope ? `${seedKey}#scope:${bundle.scope.field}` : seedKey;
	return {
		surface: bundle.surface,
		schemas: {
			schema: bundle.schema,
			uiSchema
		},
		...(bundle.derived !== undefined ? { derived: bundle.derived } : {}),
		chrome,
		chromeFieldIds: bundle.chromeFieldIds ?? [],
		projectionKey,
		// Chrome strip + cell omit live in Go prep; SPA seal is pass-through.
		sealSubmission: (value) => value
	};
}

/**
 * Domain bag from Task form bundle bindings for live Chrome/Derived JSONata —
 * no SPA Domain/Config snapshot.
 */
export function domainFromBundleBindings(bindings: Record<string, unknown>): unknown {
	return bindings.domain;
}

export function catalogsFromBundleBindings(bindings: Record<string, unknown>): unknown {
	return bindings.catalogs;
}

/** Plant day (`$today`) from the server; absent when the Config's zone did not load. */
export function todayFromBundleBindings(bindings: Record<string, unknown>): string | undefined {
	const raw = bindings.today;
	return typeof raw === 'string' && raw !== '' ? raw : undefined;
}

/**
 * Server-peeked `$next.<kind>` map.
 * Key absent / undefined ⇒ no numbering chrome (never invent a seed).
 * Key present ⇒ use the map as-is (including empty `{}`).
 */
export function numberingFromBundle(
	bundle: Pick<TaskFormBundle, 'numbering'>
): Record<string, number> | undefined {
	if (!Object.hasOwn(bundle, 'numbering') || bundle.numbering === undefined) {
		return undefined;
	}
	return bundle.numbering;
}

export function chromeDisplayFromBundleBindings(
	bindings: Record<string, unknown>
): Record<string, unknown> | undefined {
	const raw = bindings.chromeDisplay;
	if (raw == null || typeof raw !== 'object' || Array.isArray(raw)) return undefined;
	return raw as Record<string, unknown>;
}

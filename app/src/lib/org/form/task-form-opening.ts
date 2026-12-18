/**
 * The live form reads the Draft once at mount, so every source of its opening
 * value must be merged into one write before mount. Precedence, low → high:
 * bundle initialData < prior Draft < effective seed < Scope key. A non-dirty
 * prior is prefill, so initialData merges under it; a dirty prior is operator
 * work and replaces initialData (ADR-0009: cleared fields must not resurrect).
 * Scope beats a seed on the same field and drops its lock: the hidden field
 * must equal the visible tab, or the Commit lands under another tab.
 */
import type { DraftEntry, ResolvedDraftAddress } from '../drafts.js';
import { planFromTaskFormBundle, type TaskFormBundle } from './task-form-bundle.js';
import type { TaskFormPlan } from './task-form-plan.js';

export type TaskFormOpeningInput = {
	bundle: TaskFormBundle;
	address: ResolvedDraftAddress;
	scopeKey: string;
	prior: DraftEntry | null;
};

export type TaskFormOpening = {
	seededFields: readonly string[];
	/** Non-dirty seed to apply before mount; null when the Draft already holds the value. */
	write: { value: Record<string, unknown>; seededFields?: readonly string[] } | null;
	plan: TaskFormPlan;
};

export function openTaskForm({
	bundle,
	address,
	scopeKey,
	prior
}: TaskFormOpeningInput): TaskFormOpening {
	const scopeField = bundle.scope?.field;
	const initial = bundle.initialData ?? {};
	const base = prior == null ? initial : prior.dirty ? prior.value : { ...initial, ...prior.value };
	const value: Record<string, unknown> = { ...base, ...address.seed };
	if (scopeField && scopeKey !== '') value[scopeField] = scopeKey;

	const seedKeys = Object.keys(address.seed);
	// Existing-instance opens get no seed from the resolver; the bag keeps their provenance.
	const seededFields = (seedKeys.length > 0 ? seedKeys : (prior?.seededFields ?? [])).filter(
		(f) => f !== scopeField
	);

	const unchanged =
		prior == null ? Object.keys(value).length === 0 : shallowEqual(value, prior.value);
	return {
		seededFields,
		write: unchanged ? null : { value, ...(seedKeys.length > 0 ? { seededFields } : {}) },
		plan: planFromTaskFormBundle(bundle, { seededFields })
	};
}

/** Remount key: a change here means the mounted form holds a stale opening value. */
export function taskFormOpeningKey(address: ResolvedDraftAddress, scopeKey: string): string {
	const seedFields = Object.keys(address.seed).sort().join(',');
	return `${address.taskPath}|${address.draftBagInstanceKey}|${seedFields}|${scopeKey}`;
}

function shallowEqual(a: Record<string, unknown>, b: Record<string, unknown>): boolean {
	const keys = Object.keys(a);
	if (keys.length !== Object.keys(b).length) return false;
	return keys.every((k) => Object.hasOwn(b, k) && Object.is(a[k], b[k]));
}

import type { TaskAddress } from './task-address.js';
import { taskPath } from './types.js';

/** Client-only Draft bag — never part of Domain until Commit succeeds. */
export type DraftKey = string;

/** OrgSession bag entry: value plus dirty intent for marks/persist. */
export type DraftEntry = {
	value: Record<string, unknown>;
	/** Operator/QR write; sticks until clearDraft. Seed leaves this false. */
	dirty: boolean;
	/** Field names last written by URL/QR seed for this bag (operator-locked). */
	seededFields?: readonly string[];
};

/** Address for hasDirtyDraft / getDraft mark binding (projections stay pure). */
export type DraftAddress = {
	taskPath: string;
	draftBagInstanceKey: string;
};

export function draftKey(taskPath: string, jobInstanceId: string): DraftKey {
	return `${taskPath}::${jobInstanceId || '_new'}`;
}

/**
 * Stable provisional bag key from URL/QR seed so accordion L1 cannot share
 * the empty-instance bag with unseeded start or another row's seed.
 */
export function provisionalSeedDraftKey(seed: Record<string, string>): string {
	const keys = Object.keys(seed).filter(Boolean).sort();
	if (keys.length === 0) return '';
	return `seed:${keys.map((k) => `${encodeURIComponent(k)}=${encodeURIComponent(seed[k]!)}`).join('&')}`;
}

export type ResolvedDraftAddress = DraftAddress & {
	/** Effective seed TaskForm locks and applies non-dirty. */
	seed: Record<string, string>;
};

/**
 * Sole owner of the open-seed rule: href seed wins; otherwise the remembered
 * open seed applies only to a provisional Task (`jobInstanceId === ''`), since
 * an existing instance's bag is keyed by its id and never by seed.
 */
export function resolveDraftAddress(input: {
	task: Pick<TaskAddress, 'jobId' | 'taskId' | 'jobInstanceId'>;
	hrefSeed?: Record<string, string>;
	openSeed: Record<string, string> | null;
}): ResolvedDraftAddress {
	const { jobId, taskId, jobInstanceId } = input.task;
	const href: Record<string, string> = {};
	for (const [k, v] of Object.entries(input.hrefSeed ?? {})) {
		if (k) href[k] = v;
	}
	const seed =
		Object.keys(href).length > 0 ? href : jobInstanceId ? {} : { ...(input.openSeed ?? {}) };
	return {
		taskPath: taskPath(jobId, taskId),
		draftBagInstanceKey: jobInstanceId || provisionalSeedDraftKey(seed),
		seed
	};
}

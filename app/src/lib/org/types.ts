import type { TaskFormBundle } from './form/task-form-bundle.js';
import type { TimelineRoleBadge } from './timeline/types.js';

export type { TaskFormBundle };
export type { TimelineRoleBadge as RoleBadge };

export type LoadResult = {
	org: string;
	activeConfigVersion: string;
	configId: string;
	/** Viewer OperatorIdentity projection for chrome `$operator` (not Cerbos). */
	userId: string;
	displayName: string;
	/** Viewer Config role slugs (OperatorIdentity; timeline chrome, not Cerbos). */
	roles: string[];
	/** RoleDefs meta for roles (topbar chips; same shape as timeline role badges). */
	roleBadges?: TimelineRoleBadge[];
	worklist: Worklist;
	/** Always empty on home Load (ADR-0006); Task mounts use addressed fetch. */
	taskFormBundles: TaskFormBundle[];
	/** Domain revision this Load reflects (lower bound). */
	revision?: number;
};

/** Server-projected operator timeline (startsWhen / readyWhen; done after once Submission). */
export type Worklist = {
	jobs: WorklistJob[];
};

/** Authored submit cardinality on Worklist Task chrome (default once when omit). */
export type TaskSubmit = 'once' | 'many';

export type WorklistTask = {
	id: string;
	title: string;
	/** Authored Config role slugs for timeline chrome (slug∩roles; not Cerbos). */
	roles: string[];
	/**
	 * once (default) | many — In progress / Completed ignore many (ADR-0008).
	 * Omit treated as once for older wires.
	 */
	submit?: TaskSubmit;
};

export type WorklistJob = {
	jobId: string;
	canStart: boolean;
	repeatable: boolean;
	/** Authored Job display name (chrome; not the instance-label CEL). */
	title?: string;
	startLabel?: string;
	/** Authored CSS color for timeline Job card left border (chrome). */
	color?: string;
	/** Authored Task id order for chrome iteration. */
	taskIds: string[];
	tasks: WorklistTask[];
	instances: WorklistInstance[];
};

export type WorklistInstance = {
	id: string;
	label: string;
	/** Viewer-scoped path / readyWhen / role status. */
	tasks: Record<string, TaskStatus>;
	/**
	 * Domain Submission N per flat leaf taskId. Omitted when empty.
	 * Home many-recap empty vs fetch gate reads this without calling recap.
	 */
	submissionCounts?: Record<string, number>;
	/** Server: every submit: once Task done (many ignored). */
	finished?: boolean;
	/** Server: blockedReason text for not-ready (upcoming / idle) leaves only. */
	blockedReasons?: Record<string, string>;
};

/** One Org Task status vocabulary for Worklist and timeline (ADR-0018). */
export type TaskStatus = 'todo' | 'active' | 'upcoming' | 'idle' | 'done';

/** URL / wire sentinel for provisional Job start (empty jobInstanceId). */
export const PROVISIONAL_JOB_INSTANCE_ID = 'new';

export function emptyWorklist(): Worklist {
	return { jobs: [] };
}

export function worklistJobFor(
	worklist: Worklist | null | undefined,
	jobId: string
): WorklistJob | null {
	if (!worklist?.jobs?.length) return null;
	return worklist.jobs.find((row) => row.jobId === jobId) ?? null;
}

export function orderedJobIdsFromWorklist(worklist: Worklist | null | undefined): string[] {
	if (!worklist?.jobs?.length) return [];
	return worklist.jobs.map((row) => row.jobId);
}

/** Entity Domain shape (server-side / bindings bag); kinds are Org Config vocabulary. */
export type Domain = {
	submissions: Submission[];
	jobInstances: JobInstance[];
} & Record<string, EntityMap | Submission[] | JobInstance[] | undefined>;

export type EntityMap = Record<string, Record<string, unknown>>;

export type EntityTouch = {
	op: 'mint' | 'patch';
	entity: string;
	id: string;
};

export type Submission = {
	jobId: string;
	taskId: string;
	jobInstanceId?: string;
	timestamp: string;
	userId: string;
	facts: Record<string, unknown>;
	entitiesTouched: EntityTouch[];
};

export type JobInstance = {
	jobId: string;
	id: string;
	label: string;
};

export function taskPath(jobId: string, taskId: string): string {
	return `${jobId}/${taskId}`;
}

export function emptyDomain(): Domain {
	return {
		submissions: [],
		jobInstances: []
	};
}

/** Authored Task payload shape used by form fixture helpers (not on Load wire). */
export type TaskConfig = {
	id: string;
	[key: string]: unknown;
};

/** Authored Task order under a Job (array order). */
export function orderedTaskIds(tasks: TaskConfig[] | null | undefined): string[] {
	if (!tasks?.length) return [];
	return tasks.map((t) => t.id);
}

/** Lookup by Task id within an ordered Task array. */
export function taskById(
	tasks: TaskConfig[] | null | undefined,
	id: string
): TaskConfig | undefined {
	return tasks?.find((t) => t.id === id);
}

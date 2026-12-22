import type { StreamScope } from './stream-scope.js';
import type { TaskFormBundle, Worklist } from './types.js';

/** Commit wire mint knob (omit → none on server). */
export type CommitMint = { kind: 'none' } | { kind: 'startingNew' };

export type CommitRequest = StreamScope & {
	taskPath: string;
	/** Empty only with mint.startingNew; never send `_new` on the wire. */
	jobInstanceId: string;
	value: Record<string, unknown>;
	mint?: CommitMint;
	/** The role the person picked; omitted when the server offered no choice. */
	role?: string;
	/**
	 * Client draft-bag instance key (see draftBagInstanceKey). Not on the wire.
	 * Omit → clear using jobInstanceId only.
	 */
	draftBagInstanceKey?: string;
};

/** Post-Commit HttpPort link-strip item (server-resolved onSubmit.http). */
export type HttpLinkItem = {
	label: string;
	url: string;
	action: 'link' | 'download';
	filename?: string;
};

/**
 * ADR-0006 Commit `navigation` (server-evaluated; SPA navigates only).
 * `stay` parks on the submitted form; Continue uses `continueNavigation`.
 */
export type CommitNavigation = 'stay' | 'task' | 'overview' | 'home';

/** Deferred Continue target when `navigation` is stay (never stay). */
export type ContinueNavigation = 'task' | 'overview' | 'home';

export type CommitResult = {
	org: string;
	jobInstanceId: string;
	/**
	 * Domain Submission timestamp for this Commit (many-recap row key).
	 * Omitted when the wire lacks a string id.
	 */
	submissionId?: string;
	/** Server-projected timeline after this Commit (same projector as Load). */
	worklist: Worklist;
	/** Explicit destination: stay | task | overview | home. */
	navigation: CommitNavigation;
	/**
	 * When navigation is stay: deferred Continue target (home | overview | task).
	 * Omitted otherwise.
	 */
	continueNavigation?: ContinueNavigation | null;
	/** Present when navigation or continueNavigation is task. */
	nextTaskFormBundle?: TaskFormBundle | null;
	/** Successful HttpPort side-effects; empty when Task has no onSubmit.http. */
	links?: HttpLinkItem[];
	/** Domain revision this Commit wrote. */
	revision?: number;
	/** What went wrong after the work was stored. */
	failedEffects?: FailedEffect[];
};

export type FailedEffect = { code: string };

export type CommitOutcome = {
	jobInstanceId: string;
	/** Domain Submission timestamp; matches TaskRecapRow.submissionId for row highlight. */
	submissionId?: string;
	worklist: Worklist;
	navigation: CommitNavigation;
	continueNavigation: ContinueNavigation | null;
	nextTaskFormBundle: TaskFormBundle | null;
	/** Domain revision this Commit wrote. */
	revision?: number;
};

export type CommitDomainPort = {
	commit(req: CommitRequest): Promise<CommitResult>;
};

/** One place where the value breaks the form's schema, in Ajv's words; see `SchemaError` in Go. */
export type SchemaRefusalField = {
	/** Property names and 0-based list positions. */
	path: Array<string | number>;
	keyword: string;
	params: Record<string, unknown>;
};

/** What the server says besides the code of a refusal; see `Refusal` in Go. */
export type RefusalDetails = {
	/** Property path without list positions, which are in `row`. */
	field?: string[];
	label?: string;
	/** 1-based position in each list on the way to the value, outermost first. */
	row?: number[];
	min?: number;
	max?: number;
	maxBytes?: number;
	roles?: string[];
	/** Written by the Config author: shown as it is. */
	detail?: string;
	/** Entity, row or Job instance concerned. */
	id?: string;
	/** Refused Digital Link. */
	link?: string;
	/** With code `schema`. */
	fields?: SchemaRefusalField[];
};

export class CommitDomainError extends Error {
	readonly status: number;
	/** The server's, or `signed-out`, `forbidden`, `request-too-large`, `failed` for an answer without one. */
	readonly code: string;
	readonly details: RefusalDetails;

	constructor(message: string, status: number, code: string, details: RefusalDetails = {}) {
		super(message);
		this.name = 'CommitDomainError';
		this.status = status;
		this.code = code;
		this.details = details;
	}
}

/** GET /api/org/timeline — enriched Org instance timeline (server projection). */

import type { TaskStatus } from '../types.js';

export type TimelineSubmission = {
	timestamp?: string;
	timestampHuman?: string;
	userId?: string;
};

/** Allowed-role pill on a timeline substep (Config RoleDefs / Identity catalog). */
export type TimelineRoleBadge = {
	id: string;
	label: string;
	palette: string;
};

export type TimelineSubstep = {
	substepId: string;
	title: string;
	status: TaskStatus;
	statusLabel?: string;
	orgActionable?: boolean;
	/** Substep matches at least one of the operator's roles (any status). Default timeline filter. */
	forMyRole?: boolean;
	/** Viewer has a submission on this done substep — modifies the Done chip label. */
	doneByMe?: boolean;
	submitMany?: boolean;
	blockedReason?: string;
	href?: string;
	roleBadges?: TimelineRoleBadge[];
	submissions?: TimelineSubmission[];
};

export type TimelineRow = {
	id: string;
	label: string;
	expanded: boolean;
	status?: TaskStatus;
	statusLabel?: string;
	substeps: TimelineSubstep[];
};

export type TimelineStep = {
	stepId: string;
	title: string;
	substepCount: number;
	expanded: boolean;
	status?: TaskStatus;
	statusLabel?: string;
	substeps?: TimelineSubstep[];
	rows?: TimelineRow[];
};

export type TimelineMode = 'boot' | 'instance';

export type TimelineView = {
	stream: string;
	instance: string;
	mode?: TimelineMode;
	label: string;
	status: string;
	steps: TimelineStep[];
	/** Domain revision this view reflects (lower bound). */
	revision?: number;
};

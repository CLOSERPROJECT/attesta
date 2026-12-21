import { taskAddressKey, type TaskAddress } from '../task-address.js';
import { stayAftermath } from './commit-stay-recap.js';

/**
 * Own Commit (or other local write) as TimelineSession Domain-change ingress payload.
 * Not an OrgTimeline GUI type — callers use ownCommitMoved / domainChanged.
 */
export type OwnDomainChange = {
	origin: 'own';
	/** Revision the Commit wrote; null when unknown. */
	revision: number | null;
	/** Committed Task. */
	addr: TaskAddress;
	/** stay: parks on the form; advance: timeline keeps its route; leaving: route changes or off-timeline. */
	follow: 'stay' | 'advance' | 'leaving';
	submitMany: boolean;
};

/** Domain moved, as told to TimelineSession.domainChanged (ingress payload, not GUI). */
export type DomainChange = OwnDomainChange | { origin: 'foreign'; revision: number };

/** Timeline facts the policy needs. */
export type TimelineRefreshFacts = {
	routeKind: 'boot' | 'preview' | 'instance';
	hasView: boolean;
};

/** One form-refresh decision per drain batch (remount wins over soft when both apply). */
export type FormRefreshMode = 'none' | 'remount' | 'revalidate';

export type TimelineRefreshPlan = {
	/** Reload the timeline (also hydrates the Worklist on instance route). */
	timeline: boolean;
	/** Hydrate the Worklist without a timeline reload. */
	worklistOnly: boolean;
	/** Internal plan field for TimelineSession (not a GUI contract): remount vs soft-revalidate vs none. */
	formMode: FormRefreshMode;
	/** Committed Tasks in this batch: their forms are spent, so never held. */
	ownKeys: string[];
	/** Someone else wrote: an open form is held even when nothing was typed in it (ADR-0015). */
	holdOpenForms: boolean;
	/** Recaps that must refresh after this Commit (soft if ready; hard if missing/error). */
	recapRefresh: TaskAddress[];
	/** Refetch ready recaps in place. */
	revalidateRecaps: boolean;
	/** Worklist hydrate keeps the prior result if the Load fails. */
	background: boolean;
};

export function planTimelineRefresh(
	changes: DomainChange[],
	facts: TimelineRefreshFacts
): TimelineRefreshPlan {
	let timeline = false;
	let worklistOnly = false;
	let remountForms = false;
	let revalidateForms = false;
	let revalidateRecaps = false;
	let background = false;
	let holdOpenForms = false;
	const ownKeys: string[] = [];
	const recaps = new Map<string, TaskAddress>();

	for (const change of changes) {
		if (change.origin === 'foreign') {
			timeline = true;
			if (facts.routeKind === 'instance') {
				revalidateForms = true;
				revalidateRecaps = true;
				background = true;
				holdOpenForms = true;
			}
			continue;
		}

		ownKeys.push(taskAddressKey(change.addr));

		if (change.follow === 'stay') {
			timeline = true;
			remountForms = stayAftermath(change.submitMany).refreshForms || remountForms;
		} else if (change.follow === 'advance' && facts.hasView) {
			timeline = true;
			// Refresh the other forms so server chromeDisplay (e.g. weightCheck dataReport)
			// picks up Domain writes from this Commit — same as foreign tips.
			revalidateForms = true;
		} else if (change.follow === 'advance' && facts.routeKind === 'instance') {
			worklistOnly = true;
		}
		recaps.set(taskAddressKey(change.addr), change.addr);
		// Entity recaps on other Tasks may show Domain fields this Commit patched.
		revalidateRecaps = true;
	}

	const formMode: FormRefreshMode = remountForms
		? 'remount'
		: revalidateForms
			? 'revalidate'
			: 'none';

	return {
		timeline,
		worklistOnly: timeline ? false : worklistOnly,
		formMode,
		ownKeys,
		holdOpenForms,
		recapRefresh: [...recaps.values()],
		revalidateRecaps,
		background
	};
}

import { taskAddressKey, type TaskAddress } from '../task-address.js';
import { embedBodyKey, type EmbedSeed } from './timeline-embed-open.svelte.js';

/**
 * Own Commit (or other local write) as TimelineSession Domain-change ingress payload.
 * Not an OrgTimeline GUI type — callers use ownCommitMoved / domainChanged.
 */
export type OwnDomainChange = {
	origin: 'own';
	/** Revision the Commit wrote; null when unknown. */
	revision: number | null;
	/** Submitted form: address and seed, as it was open. */
	addr: TaskAddress;
	seed?: EmbedSeed;
	/** Address the Commit minted for the same Task, when the form was a Start. */
	landed?: TaskAddress;
	/** stay: parks on the form; advance: timeline keeps its route; leaving: route changes or off-timeline. */
	follow: 'stay' | 'advance' | 'leaving';
};

/** Domain moved, as told to TimelineSession.domainChanged (ingress payload, not GUI). */
export type DomainChange =
	| OwnDomainChange
	/** `refused`: found out by a Commit of this page refused as out of date. */
	| { origin: 'foreign'; revision: number; refused?: boolean };

/** Timeline facts the policy needs. */
export type TimelineRefreshFacts = {
	routeKind: 'boot' | 'preview' | 'instance';
	hasView: boolean;
};

export type TimelineRefreshPlan = {
	/** Reload the timeline (also hydrates the Worklist on instance route). */
	timeline: boolean;
	/** Hydrate the Worklist without a timeline reload. */
	worklistOnly: boolean;
	/** Refetch the cached forms. */
	forms: boolean;
	/** Forms submitted in this batch: spent, so never held. */
	ownKeys: string[];
	/** Forms the operator's own Commit just opened: held only for what they type in them. */
	landedKeys: string[];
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
	let forms = false;
	let revalidateRecaps = false;
	let background = false;
	let holdOpenForms = false;
	const ownKeys: string[] = [];
	const landedKeys: string[] = [];
	const recaps = new Map<string, TaskAddress>();

	for (const change of changes) {
		if (change.origin === 'foreign') {
			timeline = true;
			// A refused Start page is a form to bring up to date; other boot pages have none sent.
			if (facts.routeKind === 'instance' || change.refused) {
				forms = true;
				revalidateRecaps = true;
				background = true;
				holdOpenForms = true;
			}
			continue;
		}

		ownKeys.push(embedBodyKey(change.addr, change.seed));
		if (change.landed) landedKeys.push(embedBodyKey(change.landed));

		if (change.follow === 'stay') {
			timeline = true;
			// Also after a once Commit: it can unblock a Task whose form so far was a preview.
			forms = true;
		} else if (change.follow === 'advance' && facts.hasView) {
			timeline = true;
			// Refresh the other forms so server chromeDisplay (e.g. weightCheck dataReport)
			// picks up Domain writes from this Commit — same as foreign tips.
			forms = true;
		} else if (change.follow === 'advance' && facts.routeKind === 'instance') {
			worklistOnly = true;
		}
		const recapAddr = change.landed ?? change.addr;
		// A recap is addressed by Stream instance and Job instance; a Start has not got both.
		if (recapAddr.instance && !recapAddr.provisionalJob) {
			recaps.set(taskAddressKey(recapAddr), recapAddr);
		}
		// Entity recaps on other Tasks may show Domain fields this Commit patched.
		revalidateRecaps = true;
	}

	return {
		timeline,
		worklistOnly: timeline ? false : worklistOnly,
		forms,
		ownKeys,
		landedKeys,
		holdOpenForms,
		recapRefresh: [...recaps.values()],
		revalidateRecaps,
		background
	};
}

import { embedBodyKey, type EmbedSeed } from './timeline-embed-open.svelte.js';
import type { TaskAddress } from '../task-address.js';
import type { TimelineSubstep, TimelineView } from './types.js';
import { parseTaskHref } from './timeline-url.js';

export type TimelineCard = {
	/** Place on the timeline; stays when the server moves the card to another address. */
	place: string;
	/** Form cache key; null without a parsable href. */
	key: string | null;
	ref: { address: TaskAddress; seed: EmbedSeed } | null;
	sub: TimelineSubstep;
};

function mapCards(view: TimelineView, map: (card: TimelineCard) => TimelineSubstep): TimelineView {
	const mapSubs = (subs: TimelineSubstep[], nest: string) =>
		subs.map((sub) => {
			const ref = sub.href ? parseTaskHref(sub.href, view.stream, view.instance) : null;
			const key = ref ? embedBodyKey(ref.address, ref.seed) : null;
			return map({ place: `${nest}|${sub.substepId}`, key, ref, sub });
		});
	return {
		...view,
		steps: view.steps.map((step) => ({
			...step,
			...(step.substeps ? { substeps: mapSubs(step.substeps, step.stepId) } : {}),
			...(step.rows
				? {
						rows: step.rows.map((row) => ({
							...row,
							substeps: mapSubs(row.substeps, `${step.stepId}|${row.id}`)
						}))
					}
				: {})
		}))
	};
}

export function timelineCards(view: TimelineView): TimelineCard[] {
	const out: TimelineCard[] = [];
	mapCards(view, (card) => {
		out.push(card);
		return card.sub;
	});
	return out;
}

/**
 * Keeps the painted address of a card whose form is held when the server moved
 * it: a provisional Start becomes an existing Job instance once someone else
 * starts it, and the form typed for the Start would vanish with the old address.
 * That address takes no Commit any more, so the card is not actionable.
 */
export function keepHeldCards(
	painted: TimelineView | null,
	next: TimelineView,
	held: readonly string[]
): TimelineView {
	if (!painted || held.length === 0) return next;
	const heldHrefs = new Map<string, string>();
	for (const card of timelineCards(painted)) {
		if (card.key !== null && held.includes(card.key)) heldHrefs.set(card.place, card.sub.href!);
	}
	return mapCards(next, ({ place, sub }) => {
		const href = heldHrefs.get(place);
		return href === undefined || href === sub.href ? sub : { ...sub, href, orgActionable: false };
	});
}

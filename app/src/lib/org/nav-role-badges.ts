import type { TimelineRoleBadge } from './timeline/types.js';

/** Prefer Load roleBadges; fall back to slug-only chips when meta is absent. */
export function navRoleBadgesFromLoad(input: {
	roles?: string[] | null;
	roleBadges?: TimelineRoleBadge[] | null;
}): TimelineRoleBadge[] {
	const badges = input.roleBadges;
	if (badges?.length) return badges;
	const roles = input.roles ?? [];
	return roles
		.map((slug) => slug.trim())
		.filter(Boolean)
		.map((id) => ({ id, label: id, palette: 'fallback' }));
}

/** First chip + remainder for +N overflow. */
export function splitNavRoleBadges(badges: TimelineRoleBadge[]): {
	primary: TimelineRoleBadge | null;
	overflow: TimelineRoleBadge[];
} {
	if (!badges.length) return { primary: null, overflow: [] };
	return { primary: badges[0]!, overflow: badges.slice(1) };
}

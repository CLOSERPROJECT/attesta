import type { TimelineRoleBadge } from './types.js';

/** Visible pill text: label when present, else id. */
export function timelineRoleBadgeLabel(badge: TimelineRoleBadge): string {
	const label = badge.label?.trim();
	return label || badge.id;
}

/** Role pills when Show-all / projectAll is on (API order preserved by caller). */
export function timelineRoleBadgesVisible(
	projectAll: boolean,
	badges: TimelineRoleBadge[] | undefined
): TimelineRoleBadge[] {
	if (!projectAll || !badges?.length) return [];
	return badges;
}

import { navigate, p } from './index.js';
import { TIMELINE_TASK_SEARCH_KEY, encodeTimelineTaskParam } from '../org/timeline/timeline-url.js';
import type { PostCommitTarget } from '../org/worklist-nav.js';

/** Org catalog key for /my stream dashboard (matches server orgCatalogKey). */
export function orgMyStreamDashboardPath(stream: string): string {
	return `/my/streams/org-${stream}/`;
}

/** SPA instance home (timeline). Prefer this over legacy /my Org instance URLs. */
export function orgSpaInstanceHomePath(stream: string, instance: string): string {
	return p('/:stream/i/:instance', {
		params: { stream, instance }
	});
}

/** @deprecated Use orgSpaInstanceHomePath — kept for call sites that still name /my. */
export function orgMyInstanceTimelinePath(stream: string, instance: string): string {
	return orgSpaInstanceHomePath(stream, instance);
}

/**
 * Timeline soft-focus href: `/{stream}/i/{instance}?task=jobId/jobInstanceId/taskId`.
 * Legacy path-shaped Task URLs rewrite here so the timeline stays mounted.
 */
export function orgSpaTimelineTaskPath(target: {
	stream: string;
	instance: string;
	jobId: string;
	jobInstanceId: string;
	taskId: string;
}): string {
	// No stream instance yet: the Task lives on the Play board.
	const base = target.instance
		? orgSpaInstanceHomePath(target.stream, target.instance)
		: p('/:stream/new', { params: { stream: target.stream } });
	const task = encodeTimelineTaskParam({
		jobId: target.jobId,
		jobInstanceId: target.jobInstanceId,
		taskId: target.taskId
	});
	return `${base}?${TIMELINE_TASK_SEARCH_KEY}=${encodeURIComponent(task)}`;
}

/** Resolve ADR-0006 / ADR-0014 target to an href for `<a>` / Button `href` navigation. */
export function hrefOrgTarget(target: PostCommitTarget): string {
	if (target.kind === 'my') {
		return '/my';
	}
	if (target.kind === 'myStream') {
		return orgMyStreamDashboardPath(target.stream);
	}
	if (target.kind === 'home') {
		return orgSpaInstanceHomePath(target.stream, target.instance);
	}
	return orgSpaTimelineTaskPath(target);
}

/** Programmatic navigate; return value is for `throw` inside sv-router hooks. */
export function navigateOrgTargetAsync(target: PostCommitTarget): Promise<unknown> {
	if (target.kind === 'my' || target.kind === 'myStream') {
		const href = hrefOrgTarget(target);
		if (typeof window !== 'undefined') {
			window.location.assign(href);
		}
		return Promise.resolve();
	}
	if (target.kind === 'home') {
		return navigate('/:stream/i/:instance', {
			params: {
				stream: target.stream,
				instance: target.instance
			}
		});
	}
	const search = {
		[TIMELINE_TASK_SEARCH_KEY]: encodeTimelineTaskParam({
			jobId: target.jobId,
			jobInstanceId: target.jobInstanceId,
			taskId: target.taskId
		})
	};
	if (!target.instance) {
		return navigate('/:stream/new', { params: { stream: target.stream }, search });
	}
	return navigate('/:stream/i/:instance', {
		params: {
			stream: target.stream,
			instance: target.instance
		},
		search
	});
}

/** Apply ADR-0006 post-Commit / exit / deep-link target. */
export function navigateOrgTarget(target: PostCommitTarget): void {
	void navigateOrgTargetAsync(target);
}

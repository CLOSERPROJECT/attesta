import {
	normalizeTaskAddress,
	taskRouteInstanceSegment,
	type TaskAddress
} from '../task-address.js';
import { orgPathSegments } from '../nav-place.js';

/**
 * Soft SPA focus on the timeline: `?task=jobId/jobInstanceId/taskId`
 * on `/{stream}/new` or `/{stream}/i/{instance}` (provisional segment is `new`).
 * Legacy task paths rewrite to this scheme so the timeline stays mounted.
 */

export type TimelineTaskFocus = {
	jobId: string;
	jobInstanceId: string;
	taskId: string;
};

const TASK_PARAM = 'task';

export function encodeTimelineTaskParam(focus: TimelineTaskFocus): string {
	const jobInstanceId = taskRouteInstanceSegment(focus.jobInstanceId);
	return `${focus.jobId}/${jobInstanceId}/${focus.taskId}`;
}

export function parseTimelineTaskParam(raw: string | null | undefined): TimelineTaskFocus | null {
	if (!raw) return null;
	const parts = raw.split('/').filter(Boolean);
	if (parts.length !== 3) return null;
	const [jobId, jobInstanceId, taskId] = parts;
	if (!jobId || !jobInstanceId || !taskId) return null;
	return { jobId, jobInstanceId, taskId };
}

export function timelineTaskFromAddress(addr: TaskAddress): TimelineTaskFocus {
	return {
		jobId: addr.jobId,
		jobInstanceId: addr.jobInstanceId,
		taskId: addr.taskId
	};
}

export function addressFromTimelineTask(
	stream: string,
	instance: string,
	focus: TimelineTaskFocus
): TaskAddress {
	return normalizeTaskAddress({
		stream,
		instance,
		jobId: focus.jobId,
		jobInstanceId: focus.jobInstanceId,
		taskId: focus.taskId
	});
}

export function readTimelineTaskFromSearch(
	search: string | URLSearchParams | Record<string, string | number | boolean>
): TimelineTaskFocus | null {
	if (typeof search === 'string') {
		const q = search.startsWith('?') ? search.slice(1) : search;
		return parseTimelineTaskParam(new URLSearchParams(q).get(TASK_PARAM));
	}
	if (search instanceof URLSearchParams) {
		return parseTimelineTaskParam(search.get(TASK_PARAM));
	}
	const raw = search[TASK_PARAM];
	return parseTimelineTaskParam(raw == null ? null : String(raw));
}

/** Build timeline href with optional `?task=`; drops the param when focus is null. */
export function timelineHrefWithTask(pathname: string, focus: TimelineTaskFocus | null): string {
	const url = new URL(pathname, 'http://board.local');
	if (focus) {
		url.searchParams.set(TASK_PARAM, encodeTimelineTaskParam(focus));
	} else {
		url.searchParams.delete(TASK_PARAM);
	}
	const qs = url.searchParams.toString();
	return qs ? `${url.pathname}?${qs}` : url.pathname;
}

export function focusMatchesAddress(focus: TimelineTaskFocus | null, addr: TaskAddress): boolean {
	if (!focus) return false;
	const normalized = addressFromTimelineTask(addr.stream, addr.instance, focus);
	return (
		normalized.jobId === addr.jobId &&
		normalized.taskId === addr.taskId &&
		normalized.jobInstanceId === addr.jobInstanceId &&
		normalized.provisionalJob === addr.provisionalJob
	);
}

/**
 * Parse a timeline/card href (with or without `/app` base) into a Task address
 * plus optional `seed.*` query bag.
 */
export function parseTaskHref(
	href: string,
	fallbackStream = '',
	fallbackInstance = ''
): { address: TaskAddress; seed: Record<string, string> } | null {
	let path = href.trim();
	if (!path) return null;
	const seed: Record<string, string> = {};
	try {
		const asUrl = new URL(path, 'http://board.local');
		path = asUrl.pathname;
		for (const [key, value] of asUrl.searchParams.entries()) {
			if (key.startsWith('seed.')) {
				const field = key.slice('seed.'.length);
				if (field) seed[field] = value;
			}
		}
	} catch {
		const q = path.indexOf('?');
		if (q >= 0) {
			const params = new URLSearchParams(path.slice(q + 1));
			path = path.slice(0, q);
			for (const [key, value] of params.entries()) {
				if (key.startsWith('seed.')) {
					const field = key.slice('seed.'.length);
					if (field) seed[field] = value;
				}
			}
		}
	}
	if (path.startsWith('/app/')) {
		path = path.slice('/app'.length);
	}
	const segments = orgPathSegments(path);
	// Instance timeline: /{stream}/i/{instance}/{job}/{jobInstance}/{task}
	if (segments.length === 6 && segments[1] === 'i') {
		return {
			address: normalizeTaskAddress({
				stream: segments[0] ?? fallbackStream,
				instance: segments[2] ?? fallbackInstance,
				jobId: segments[3] ?? '',
				jobInstanceId: segments[4] ?? '',
				taskId: segments[5] ?? ''
			}),
			seed
		};
	}
	// Play boot: /{stream}/new/{job}/{jobInstance}/{task} (stream instance blank)
	if (segments.length === 5 && segments[1] === 'new') {
		return {
			address: normalizeTaskAddress({
				stream: segments[0] ?? fallbackStream,
				instance: fallbackInstance || '',
				jobId: segments[2] ?? '',
				jobInstanceId: segments[3] ?? '',
				taskId: segments[4] ?? ''
			}),
			seed
		};
	}
	return null;
}

export const TIMELINE_TASK_SEARCH_KEY = TASK_PARAM;

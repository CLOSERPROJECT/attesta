import * as m from '#lib/paraglide/messages.js';

import type { TaskFormBundle } from './form/task-form-bundle.js';
import { appendStreamScope, orgFromPageSearch } from './stream-scope.js';
import { TaskFormError, type TaskFormPort, type TaskFormRequest } from './task-form-port.js';

export type HttpTaskFormPortOptions = {
	fetch?: typeof fetch;
	/** Origin prefix; empty = same-origin (Go hosts `/app` + `/api/org/…`). */
	baseUrl?: string;
	/** Override page search for PA `org=` (tests / non-DOM). Default: window.location.search. */
	pageSearch?: string | URLSearchParams;
};

function taskFormQuery(req: TaskFormRequest, pageSearch?: string | URLSearchParams): string {
	const params = new URLSearchParams({
		jobId: req.jobId,
		taskId: req.taskId
	});
	if (req.jobInstanceId !== undefined) {
		params.set('jobInstanceId', req.jobInstanceId);
	}
	if (req.seed) {
		for (const [field, value] of Object.entries(req.seed)) {
			if (!field) continue;
			params.set(`seed.${field}`, value);
		}
	}
	const org =
		req.org?.trim() ||
		orgFromPageSearch(
			pageSearch ?? (typeof window !== 'undefined' ? window.location.search : '')
		);
	appendStreamScope(params, {
		stream: req.stream,
		instance: req.instance,
		preview: req.preview,
		org
	});
	return params.toString();
}

function taskFormUrl(
	base: string,
	req: TaskFormRequest,
	pageSearch?: string | URLSearchParams
): string {
	return `${base}/api/org/task-form?${taskFormQuery(req, pageSearch)}`;
}

function taskFormNumberingUrl(
	base: string,
	req: TaskFormRequest,
	pageSearch?: string | URLSearchParams
): string {
	return `${base}/api/org/task-form/numbering?${taskFormQuery(req, pageSearch)}`;
}

export function createHttpTaskFormPort(options: HttpTaskFormPortOptions = {}): TaskFormPort {
	const fetchFn = options.fetch ?? fetch;
	const base = options.baseUrl ?? '';

	return {
		async fetch(req) {
			const res = await fetchFn(taskFormUrl(base, req, options.pageSearch), {
				method: 'GET',
				credentials: 'include',
				headers: { Accept: 'application/json' },
				cache: 'no-store'
			});
			if (!res.ok) {
				const detail = (await res.text().catch(() => '')).trim();
				throw new TaskFormError(
					detail || m.org_task_form_failed({ status: res.status }),
					res.status
				);
			}
			return (await res.json()) as TaskFormBundle;
		},
		async peekNumbering(req, draft) {
			const res = await fetchFn(taskFormNumberingUrl(base, req, options.pageSearch), {
				method: 'POST',
				credentials: 'include',
				headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
				cache: 'no-store',
				body: JSON.stringify({ draft })
			});
			if (!res.ok) {
				const detail = (await res.text().catch(() => '')).trim();
				throw new TaskFormError(
					detail || m.org_task_form_failed({ status: res.status }),
					res.status
				);
			}
			const body = (await res.json()) as Record<string, unknown>;
			// Key absent ⇒ no `$next` chrome; key present ⇒ use map (possibly empty).
			if (!Object.hasOwn(body, 'numbering')) {
				return undefined;
			}
			const raw = body.numbering;
			if (raw == null || typeof raw !== 'object' || Array.isArray(raw)) {
				return undefined;
			}
			return raw as Record<string, number>;
		}
	};
}

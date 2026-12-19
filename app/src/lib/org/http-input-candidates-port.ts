import * as m from '#lib/paraglide/messages.js';

import {
	InputCandidatesHttpError,
	type CandidatePage,
	type InputCandidatesPort,
	type InputResolveResult
} from './input-candidates-port.js';

export type HttpInputCandidatesPortOptions = {
	fetch?: typeof fetch;
	/** Origin prefix; empty = same-origin (Go hosts `/app` + `/api/org/…`). */
	baseUrl?: string;
};

export function createHttpInputCandidatesPort(
	options: HttpInputCandidatesPortOptions = {}
): InputCandidatesPort {
	const fetchFn = options.fetch ?? fetch;
	const base = options.baseUrl ?? '';

	return {
		async list(input, query) {
			const params = new URLSearchParams({
				stream: input.stream,
				kind: input.kind,
				field: input.field
			});
			if (query.q?.trim()) params.set('q', query.q.trim());
			if (query.cursor) params.set('cursor', query.cursor);
			const res = await fetchFn(`${base}/api/org/input-candidates?${params}`, {
				credentials: 'include',
				headers: { Accept: 'application/json' },
				cache: 'no-store'
			});
			if (!res.ok) {
				throw new InputCandidatesHttpError(
					m.org_input_candidates_failed({ status: res.status }),
					res.status
				);
			}
			const page = (await res.json()) as CandidatePage;
			return { items: page.items ?? [], next: page.next || undefined };
		},

		async resolve(input, raw) {
			const res = await fetchFn(`${base}/api/org/input-resolve`, {
				method: 'POST',
				credentials: 'include',
				headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
				cache: 'no-store',
				body: JSON.stringify({ ...input, raw })
			});
			// 200 = candidate; 422 = typed refusal — both JSON bodies.
			if (res.status === 200 || res.status === 422) {
				return (await res.json()) as InputResolveResult;
			}
			throw new InputCandidatesHttpError(
				m.org_input_resolve_failed({ status: res.status }),
				res.status
			);
		}
	};
}

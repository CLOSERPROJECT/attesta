/** Org API stream + optional stream-instance query scope. */
export type StreamScope = {
	stream: string;
	/** Omit / empty for Play and cold qr-resolve. */
	instance?: string;
	/** Boot preview blueprint (`preview=1`); ignored when instance is set. */
	preview?: boolean;
	/** PA page/query org (ADR-0017); omit when affiliate session OrgSlug applies. */
	org?: string;
};

/** Read `org` from a page URL search string or params. Blank/absent → undefined. */
export function orgFromPageSearch(
	search: string | URLSearchParams = typeof window !== 'undefined' ? window.location.search : ''
): string | undefined {
	const params =
		typeof search === 'string'
			? new URLSearchParams(search.startsWith('?') ? search.slice(1) : search)
			: search;
	const org = params.get('org')?.trim();
	return org || undefined;
}

/** Append stream (+ optional instance / preview / org) query params for /api/org/* ports. */
export function appendStreamScope(params: URLSearchParams, scope: StreamScope): URLSearchParams {
	params.set('stream', scope.stream);
	const instance = scope.instance?.trim();
	if (instance) {
		params.set('instance', instance);
	} else if (scope.preview) {
		params.set('preview', '1');
	}
	const org = scope.org?.trim();
	if (org) {
		params.set('org', org);
	}
	return params;
}

/** Build stream (+ optional instance / preview / org) query string for /api/org/*. */
export function streamScopeQuery(scope: StreamScope): string {
	return appendStreamScope(new URLSearchParams(), scope).toString();
}

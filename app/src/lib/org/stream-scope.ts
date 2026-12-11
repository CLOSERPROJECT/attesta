/** Org API stream + optional stream-instance query scope. */
export type StreamScope = {
	stream: string;
	/** Omit / empty for Play and cold qr-resolve. */
	instance?: string;
	/** Boot preview blueprint (`preview=1`); ignored when instance is set. */
	preview?: boolean;
};

/** Append stream (+ optional instance / preview) query params for /api/org/* ports. */
export function appendStreamScope(params: URLSearchParams, scope: StreamScope): URLSearchParams {
	params.set('stream', scope.stream);
	const instance = scope.instance?.trim();
	if (instance) {
		params.set('instance', instance);
	} else if (scope.preview) {
		params.set('preview', '1');
	}
	return params;
}

/** Build `?stream=…&instance=…` (instance omitted when empty). */
export function streamScopeQuery(scope: StreamScope): string {
	return appendStreamScope(new URLSearchParams(), scope).toString();
}

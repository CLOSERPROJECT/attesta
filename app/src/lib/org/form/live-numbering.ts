/**
 * Live `$next` peeks over the current draft (ADR-0021: server peek, no reserve).
 * Explicit states — never encode unbound as `undefined`/`{}` with a baseline fallback.
 */

export type LiveNumberingState =
	| { kind: 'seed'; map: Record<string, number> }
	| { kind: 'pending' }
	| { kind: 'peeked'; map: Record<string, number> }
	| { kind: 'unbound' };

export function unboundLiveNumbering(): LiveNumberingState {
	return { kind: 'unbound' };
}

/** Chrome `$next` bind: map binds; undefined leaves `$next` unbound. */
export function forChrome(state: LiveNumberingState): Record<string, number> | undefined {
	switch (state.kind) {
		case 'seed':
		case 'peeked':
			return state.map;
		case 'pending':
		case 'unbound':
			return undefined;
	}
}

/**
 * Next state from bundle baseline + draft vs initial.
 * `baseline === undefined` (key absent) ⇒ unbound, never invent a seed.
 * Present baseline (including `{}`) seeds / peeks; dirty drafts go pending
 * (never keep seed / never `?? baseline`); caller peeks when `shouldPeek`.
 */
export function transitionLiveNumbering(
	baseline: Record<string, number> | undefined,
	draft: Record<string, unknown>,
	initial: Record<string, unknown>
): { state: LiveNumberingState; shouldPeek: boolean } {
	if (baseline === undefined) {
		return { state: { kind: 'unbound' }, shouldPeek: false };
	}
	if (JSON.stringify(draft) === JSON.stringify(initial)) {
		return { state: { kind: 'seed', map: baseline }, shouldPeek: false };
	}
	return { state: { kind: 'pending' }, shouldPeek: true };
}

/** After a re-peek settles; omit / fail → unbound (never seed baseline). */
export function settleLiveNumberingPeek(
	next: Record<string, number> | undefined
): LiveNumberingState {
	if (next === undefined) return { kind: 'unbound' };
	return { kind: 'peeked', map: next };
}

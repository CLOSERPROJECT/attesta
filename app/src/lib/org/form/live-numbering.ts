/**
 * Live `$next` peeks over the current draft (ADR-0021: server peek, no reserve).
 * Explicit states — never encode unbound as `undefined`/`{}` with a baseline fallback.
 */

export type LiveNumberingState =
	| { kind: 'seed'; map: Record<string, number> }
	/** In-flight re-peek; `map` is the last bound paint (stale-while-revalidate). */
	| { kind: 'pending'; map: Record<string, number> }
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
		case 'pending':
			return state.map;
		case 'unbound':
			return undefined;
	}
}

function holdMap(
	previous: LiveNumberingState | undefined,
	baseline: Record<string, number>
): Record<string, number> {
	if (
		previous?.kind === 'seed' ||
		previous?.kind === 'peeked' ||
		previous?.kind === 'pending'
	) {
		return previous.map;
	}
	return baseline;
}

/**
 * For a form that takes no Commit: the server refuses its peek, so bind what was
 * last shown (or the baseline) instead of asking.
 */
export function holdLiveNumbering(
	baseline: Record<string, number> | undefined,
	previous: LiveNumberingState
): LiveNumberingState {
	if (baseline === undefined) return { kind: 'unbound' };
	return { kind: 'seed', map: holdMap(previous, baseline) };
}

/**
 * Next state from bundle baseline + draft vs initial.
 * `baseline === undefined` (key absent) ⇒ unbound, never invent a seed.
 * Present baseline (including `{}`) seeds / peeks; dirty drafts go pending with a
 * chrome hold from the previous bind (or baseline) — never clear `$next` mid-flight
 * (that paints chrome-failed on every keystroke). Caller peeks when `shouldPeek`.
 * Failed / omitted settle still goes unbound (never pretend seed succeeded).
 */
export function transitionLiveNumbering(
	baseline: Record<string, number> | undefined,
	draft: Record<string, unknown>,
	initial: Record<string, unknown>,
	previous?: LiveNumberingState
): { state: LiveNumberingState; shouldPeek: boolean } {
	if (baseline === undefined) {
		return { state: { kind: 'unbound' }, shouldPeek: false };
	}
	if (JSON.stringify(draft) === JSON.stringify(initial)) {
		return { state: { kind: 'seed', map: baseline }, shouldPeek: false };
	}
	return {
		state: { kind: 'pending', map: holdMap(previous, baseline) },
		shouldPeek: true
	};
}

/** After a re-peek settles; omit / fail → unbound (never seed baseline). */
export function settleLiveNumberingPeek(
	next: Record<string, number> | undefined
): LiveNumberingState {
	if (next === undefined) return { kind: 'unbound' };
	return { kind: 'peeked', map: next };
}

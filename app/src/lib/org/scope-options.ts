/** URL search key holding the active scope catalog key. */
export const SCOPE_SEARCH_KEY = 'scope';

/** `count` is absent until a recap supplies it (form-only Tasks show no counts). */
export type ScopeTabOption = {
	key: string;
	label: string;
	count?: number;
	palette?: string;
};

// Deliberate twin of the server resolve (empty or unknown → first key): the form bundle paints tabs and fills the hidden field before any Recap lands.
export function resolveActiveScope(
	options: readonly ScopeTabOption[],
	urlKey: string | null
): string {
	if (urlKey != null && options.some((o) => o.key === urlKey)) return urlKey;
	return options[0]?.key ?? '';
}

/**
 * Raw `?scope=` without importing sv-router, which reads `globalThis.location`
 * at import and so cannot load in node unit tests.
 */
export function scopeFromLocation(): string | null {
	const search = globalThis.location?.search;
	if (!search) return null;
	return new URLSearchParams(search).get(SCOPE_SEARCH_KEY);
}

/** Bundle tabs (labels, order) with Recap counts by key; no Recap → no counts. */
export function withRecapCounts(
	options: readonly ScopeTabOption[],
	counted: readonly { key: string; count: number }[] | undefined
): ScopeTabOption[] {
	if (!counted) return [...options];
	const counts = new Map(counted.map((o) => [o.key, o.count]));
	return options.map((o) => {
		const count = counts.get(o.key);
		return count === undefined ? o : { ...o, count };
	});
}

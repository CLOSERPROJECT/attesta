/**
 * First paint / empty seen → seed all next keys, appear none.
 * Empty next while still unseeded leaves seen null (do not pretend we seeded).
 * Later → keys in next but not seen are newly appeared; merge into seen.
 */
export function absorbAppearedKeys(
	seen: null,
	next: Iterable<string>
): { seen: Set<string> | null; appeared: string[] };
export function absorbAppearedKeys(
	seen: ReadonlySet<string>,
	next: Iterable<string>
): { seen: Set<string>; appeared: string[] };
export function absorbAppearedKeys(
	seen: ReadonlySet<string> | null,
	next: Iterable<string>
): { seen: Set<string> | null; appeared: string[] };
export function absorbAppearedKeys(
	seen: ReadonlySet<string> | null,
	next: Iterable<string>
): { seen: Set<string> | null; appeared: string[] } {
	const nextSet = new Set<string>();
	for (const key of next) nextSet.add(key);

	if (seen == null) {
		if (nextSet.size === 0) return { seen: null, appeared: [] };
		return { seen: nextSet, appeared: [] };
	}

	const appeared: string[] = [];
	for (const key of nextSet) {
		if (!seen.has(key)) appeared.push(key);
	}

	const merged = new Set(seen);
	for (const key of nextSet) merged.add(key);
	return { seen: merged, appeared };
}

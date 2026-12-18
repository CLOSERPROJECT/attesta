import { isRolePaletteName } from './role-palette-name.js';

/** URL search key holding the active scope catalog key. */
export const SCOPE_SEARCH_KEY = 'scope';

/** `count` is absent until a recap supplies it (form-only Tasks show no counts). */
export type ScopeTabOption = {
	key: string;
	label: string;
	count?: number;
	palette?: string;
};

/** Tabs from a bundle catalog (`bindings.catalogs[from]`): catalog order, no counts. */
export function catalogScopeOptions(catalogs: unknown, from: string): ScopeTabOption[] {
	if (catalogs == null || typeof catalogs !== 'object' || Array.isArray(catalogs)) return [];
	const rows = (catalogs as Record<string, unknown>)[from];
	if (!Array.isArray(rows)) return [];
	const out: ScopeTabOption[] = [];
	for (const item of rows) {
		if (item == null || typeof item !== 'object' || Array.isArray(item)) continue;
		const row = item as Record<string, unknown>;
		if (typeof row.key !== 'string' || row.key === '') continue;
		const label = typeof row.label === 'string' && row.label.trim() !== '' ? row.label : row.key;
		const color = typeof row.color === 'string' ? row.color : '';
		out.push(
			isRolePaletteName(color) ? { key: row.key, label, palette: color } : { key: row.key, label }
		);
	}
	return out;
}

/** URL key when it names an option; otherwise the first option (server default). */
export function resolveActiveScope(
	options: readonly ScopeTabOption[],
	urlKey: string | null
): string {
	if (urlKey != null && options.some((o) => o.key === urlKey)) return urlKey;
	return options[0]?.key ?? '';
}

/** Draft with `field` set to the active scope key; null when already set (no write needed). */
export function withScopeKey(
	draft: Record<string, unknown> | null | undefined,
	field: string,
	key: string
): Record<string, unknown> | null {
	if (key === '' || draft?.[field] === key) return null;
	return { ...draft, [field]: key };
}

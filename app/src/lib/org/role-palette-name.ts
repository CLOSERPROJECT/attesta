/** Authorable role-palette names (mirrors server/internal/palette.Keys). */
const ROLE_PALETTE_NAMES = new Set([
	'red',
	'orange',
	'amber',
	'yellow',
	'lime',
	'green',
	'emerald',
	'teal',
	'cyan',
	'sky',
	'blue',
	'indigo',
	'violet',
	'purple',
	'fuchsia',
	'pink',
	'rose'
]);

/** True when `name` is an authorable palette (not `fallback`, not hex). */
export function isRolePaletteName(name: string): boolean {
	return ROLE_PALETTE_NAMES.has(name);
}

/**
 * Resolve a role-palette name for an enum option key from `bindings.catalogs`.
 * Catalog rows author `color`; accepts `palette` if already projected.
 * First matching key across catalog lists wins; invalid/missing → undefined.
 */
export function paletteForCatalogKey(catalogs: unknown, key: string): string | undefined {
	if (key === '' || catalogs == null || typeof catalogs !== 'object' || Array.isArray(catalogs)) {
		return undefined;
	}
	for (const rows of Object.values(catalogs as Record<string, unknown>)) {
		if (!Array.isArray(rows)) continue;
		for (const item of rows) {
			if (item == null || typeof item !== 'object' || Array.isArray(item)) continue;
			const row = item as Record<string, unknown>;
			if (row.key !== key) continue;
			const raw =
				typeof row.color === 'string'
					? row.color
					: typeof row.palette === 'string'
						? row.palette
						: '';
			return isRolePaletteName(raw) ? raw : undefined;
		}
	}
	return undefined;
}

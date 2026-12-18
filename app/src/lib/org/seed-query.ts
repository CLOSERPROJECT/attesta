import { resolveDraftAddress } from './drafts.js';

/**
 * §7 / #311: `?seed.<field>=…` on start Task (and Play) routes — capture then
 * strip so seedDraft runs once, mirroring cold `entityId`.
 */
export function takeSeedQueryParams(href: string): {
	seed: Record<string, string>;
	strippedHref: string;
} {
	let url: URL;
	try {
		url = new URL(href);
	} catch {
		return { seed: {}, strippedHref: href };
	}
	const seed: Record<string, string> = {};
	const toDelete: string[] = [];
	for (const [key, value] of url.searchParams.entries()) {
		if (!key.startsWith('seed.')) continue;
		const field = key.slice('seed.'.length);
		if (!field) continue;
		seed[field] = value;
		toDelete.push(key);
	}
	for (const key of toDelete) {
		url.searchParams.delete(key);
	}
	const qs = url.searchParams.toString();
	const strippedHref = `${url.pathname}${qs ? `?${qs}` : ''}${url.hash}`;
	return { seed, strippedHref };
}

export type SeedQueryDraftBag = {
	getDraft: (taskPath: string, draftInstanceKey: string) => Record<string, unknown> | null;
	seedDraft: (
		taskPath: string,
		draftInstanceKey: string,
		value: Record<string, unknown>,
		seededFields?: readonly string[]
	) => void;
	/** Keep seed field names after URL strip so the timeline form can lock. */
	rememberOpenSeed?: (taskPath: string, seed: Record<string, string>) => void;
	/** Unseeded provisional open — drop prior seed lock pointer. */
	clearOpenSeed?: (taskPath: string) => void;
};

export type ApplyUrlSeedResult = {
	draftBagInstanceKey: string;
	seededFields: string[];
};

/** Merge seed fields into the Task draft bag (non-dirty); seed wins for those keys. */
export function applyUrlSeed(
	seed: Record<string, string>,
	addr: { jobId: string; taskId: string; jobInstanceId: string },
	drafts: SeedQueryDraftBag
): ApplyUrlSeedResult {
	const { taskPath: path, draftBagInstanceKey: key } = resolveDraftAddress({
		task: addr,
		hrefSeed: seed,
		openSeed: null
	});
	const seededFields = Object.keys(seed).filter(Boolean);
	if (seededFields.length === 0) {
		drafts.clearOpenSeed?.(path);
		return { draftBagInstanceKey: key, seededFields: [] };
	}
	const prior = drafts.getDraft(path, key) ?? {};
	drafts.seedDraft(path, key, { ...prior, ...seed }, seededFields);
	drafts.rememberOpenSeed?.(path, seed);
	return { draftBagInstanceKey: key, seededFields };
}

/** Apply `?seed.*` once via seedDraft; returns stripped href when seed was present. */
export function applySeedQueryParams(
	href: string,
	drafts: SeedQueryDraftBag,
	addr: { jobId: string; taskId: string; jobInstanceId: string }
): string | null {
	const { seed, strippedHref } = takeSeedQueryParams(href);
	if (Object.keys(seed).length === 0) return null;
	applyUrlSeed(seed, addr, drafts);
	return strippedHref;
}

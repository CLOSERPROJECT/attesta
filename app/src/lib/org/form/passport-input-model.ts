import type { PassportCandidate } from '../input-candidates-port.js';

/** Declared input as projected by Go into `ui:options.passportInput`. */
export type PassportInputOptions = {
	kind: string;
	field: string;
	many: boolean;
	max?: number;
	sources: string[];
	label?: { one: string; other: string };
};

export function parsePassportInputOptions(raw: unknown): PassportInputOptions | null {
	if (!raw || typeof raw !== 'object') return null;
	const o = raw as Record<string, unknown>;
	if (typeof o.kind !== 'string' || typeof o.field !== 'string') return null;
	const label = o.label as { one?: unknown; other?: unknown } | undefined;
	return {
		kind: o.kind,
		field: o.field,
		many: o.many === true,
		max: typeof o.max === 'number' && o.max > 0 ? o.max : undefined,
		sources: Array.isArray(o.sources) ? o.sources.filter((s) => typeof s === 'string') : [],
		label:
			label && typeof label.one === 'string' && typeof label.other === 'string'
				? { one: label.one, other: label.other }
				: undefined
	};
}

/** Selected Digital Link paths, whatever shape the draft holds. */
export function selectedLinks(value: unknown): string[] {
	if (typeof value === 'string') return value ? [value] : [];
	if (Array.isArray(value)) return value.filter((v): v is string => typeof v === 'string');
	return [];
}

export type Pick = { value: string | string[] | undefined; refused?: 'max' };

/**
 * Next form value after choosing `link`. Single replaces; many appends (a repeat
 * pick is a no-op) up to `max`.
 */
export function pick(opts: PassportInputOptions, current: unknown, link: string): Pick {
	if (!opts.many) return { value: link };
	const links = selectedLinks(current);
	if (links.includes(link)) return { value: links };
	if (opts.max !== undefined && links.length >= opts.max) return { value: links, refused: 'max' };
	return { value: [...links, link] };
}

export function unpick(opts: PassportInputOptions, current: unknown, link: string) {
	if (!opts.many) return undefined;
	return selectedLinks(current).filter((l) => l !== link);
}

/** Product, id, lot and issuer, each said once. */
export function candidateIdentity(c: PassportCandidate): string {
	const names = new Set([c.productName?.trim(), c.subjectId, c.lot].filter(Boolean));
	return [...names, `${c.org}/${c.stream}`].join(' · ');
}

/** A pasted URL or Digital Link path, which names one Passport rather than searching. */
export function looksLikeDigitalLink(raw: string): boolean {
	return /^(https?:\/\/\S+|\/01\/\S+)$/i.test(raw.trim());
}

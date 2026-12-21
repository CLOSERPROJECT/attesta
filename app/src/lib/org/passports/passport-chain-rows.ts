import type { LinkedPassport } from './types.js';

export type ChainRow = {
	key: string;
	href: string;
	label: string;
	/** `org/stream`, plus the input field it fills when known. */
	meta: string;
};

/** One row per neighbour; a Passport reached through two fields appears once per field. */
export function chainRows(links: readonly LinkedPassport[]): ChainRow[] {
	return links.map((link) => ({
		key: `${link.digitalLink}#${link.field ?? ''}`,
		href: link.digitalLink,
		label: link.label || link.subjectId,
		meta: [`${link.org}/${link.stream}`, link.field].filter(Boolean).join(' · ')
	}));
}

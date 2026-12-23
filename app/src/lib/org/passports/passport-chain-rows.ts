import { getLocale } from '#lib/paraglide/runtime.js';

import { formatSubmissionTimestamp } from '../submission-table.js';
import type { LinkedPassport } from './types.js';

export type ChainRow = {
	key: string;
	href: string;
	label: string;
	/** Id (unless it is the label), issue date, `org/stream`, and the input field when known. */
	meta: string;
};

/** One row per neighbour; a Passport reached through two fields appears once per field. */
export function chainRows(
	links: readonly LinkedPassport[],
	locale: string = getLocale()
): ChainRow[] {
	return links.map((link) => {
		const label = link.label || link.subjectId;
		return {
			key: `${link.digitalLink}#${link.field ?? ''}`,
			href: link.digitalLink,
			label,
			meta: [
				link.subjectId !== label && link.subjectId,
				link.issuedAt && formatSubmissionTimestamp(link.issuedAt, locale),
				`${link.org}/${link.stream}`,
				link.field
			]
				.filter(Boolean)
				.join(' · ')
		};
	});
}

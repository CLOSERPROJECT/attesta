import * as m from '#lib/paraglide/messages.js';
import { getLocale } from '#lib/paraglide/runtime.js';

/** What a Passport says beside its facts. A part that only the Commit can work out is missing. */
export type PassportStatement = {
	productName?: string;
	description?: string;
	lot?: string;
	serial?: string;
	untp?: {
		category?: { code: string; name: string; scheme: { name: string } };
		facility?: { name: string };
		country?: string;
	};
};

type Line = { label: string; value: string };

const stated = (lines: readonly { label: string; value?: string }[]): Line[] =>
	lines.filter((line): line is Line => Boolean(line.value));

export function identityLines(passport: PassportStatement): Line[] {
	return stated([
		{ label: m.passport_preview_name(), value: passport.productName },
		{ label: m.passport_preview_description(), value: passport.description },
		{ label: m.passport_preview_lot(), value: passport.lot },
		{ label: m.passport_preview_serial(), value: passport.serial }
	]);
}

/** Worded like the public page (`originBlock` in server/internal/public/passport.go). */
export function originLines({ untp }: PassportStatement): Line[] {
	const { category, facility, country } = untp ?? {};
	return stated([
		{
			label: m.passport_preview_category(),
			value: category && `${category.name} (${category.scheme.name}, ${category.code})`
		},
		{ label: m.passport_preview_facility(), value: facility?.name },
		{ label: m.passport_preview_country(), value: country && countryName(country) }
	]);
}

function countryName(code: string): string {
	return `${new Intl.DisplayNames([getLocale()], { type: 'region' }).of(code)} (${code})`;
}

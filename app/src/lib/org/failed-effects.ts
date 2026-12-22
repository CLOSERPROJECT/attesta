import * as m from '#lib/paraglide/messages.js';
import { getLocale } from '#lib/paraglide/runtime.js';

import type { FailedEffect } from './commit-port.js';

// Codes of commit_effects.go.
const WHAT: Record<string, () => string> = {
	'next-form-failed': () => m.effect_next_form(),
	'http-failed': () => m.effect_http(),
	'links-not-saved': () => m.effect_links()
};

/** Null when nothing failed. The work is stored either way, so this must never read as a refusal. */
export function failedEffectsNotice(failed: readonly FailedEffect[] | undefined): string | null {
	if (!failed?.length) return null;
	const what = new Set(failed.map((f) => (WHAT[f.code] ?? (() => m.effect_other()))()));
	// "could not … or …": each one failed, and English does not join them with "and" there.
	const list = new Intl.ListFormat(getLocale(), { type: 'disjunction' });
	return m.effects_saved_but({ what: list.format(what) });
}

import { describe, expect, test } from 'vitest';

import { overwriteGetLocale } from '#lib/paraglide/runtime.js';

import { failedEffectsNotice } from './failed-effects.js';
import { OrgSession } from './session.svelte.js';
import { orgToast } from './toast.svelte.js';
import { emptyWorklist } from './types.js';

describe('failedEffectsNotice', () => {
	test('says nothing when everything worked', () => {
		expect(failedEffectsNotice(undefined)).toBeNull();
		expect(failedEffectsNotice([])).toBeNull();
	});

	test.each([
		['en', 'Your work is saved, but we could not', 'save a link'],
		['it', 'Il lavoro è salvato, ma non è stato possibile', 'salvare un collegamento']
	] as const)('says the work is saved and what was not done (%s)', (locale, saved, what) => {
		overwriteGetLocale(() => locale);
		const text = failedEffectsNotice([{ code: 'http-failed' }, { code: 'links-not-saved' }]);
		expect(text).toContain(saved);
		expect(text).toContain(what);
	});

	test.each([
		['en', 'open the next form and save a link'],
		['it', 'aprire il modulo successivo e salvare un collegamento']
	] as const)('lists what failed as a sentence does (%s)', (locale, list) => {
		overwriteGetLocale(() => locale);
		expect(
			failedEffectsNotice([{ code: 'next-form-failed' }, { code: 'links-not-saved' }])
		).toContain(list);
	});

	test('still reads as saved for a step it does not know', () => {
		overwriteGetLocale(() => 'en');
		expect(failedEffectsNotice([{ code: 'signing-failed' }])).toContain('Your work is saved');
	});
});

describe('a Commit with a failed follow-up step', () => {
	test('succeeds, and shows the notice instead of a refusal', async () => {
		overwriteGetLocale(() => 'en');
		orgToast.dismiss();
		const session = new OrgSession({
			load: { load: () => Promise.reject(new Error('unused')) },
			commit: {
				commit: async () => ({
					org: 'acme',
					jobInstanceId: 'V1',
					worklist: emptyWorklist(),
					navigation: 'home' as const,
					failedEffects: [{ code: 'next-form-failed' }]
				})
			},
			hydrate: false
		});
		session.result = { worklist: emptyWorklist() } as never;
		const outcome = await session.commit({
			stream: 's',
			taskPath: 'visit/open',
			jobInstanceId: 'V1',
			value: {}
		});
		expect(outcome).not.toBeNull();
		expect(session.commitError).toBeNull();
		expect(orgToast.message).toBe(failedEffectsNotice([{ code: 'next-form-failed' }]));
		orgToast.dismiss();
	});
});

import { render } from 'svelte/server';
import { describe, expect, test } from 'vitest';

import * as m from '#lib/paraglide/messages.js';

import SubmitContextFixture from '../form/submit-context-fixture.svelte';
import HeldFormNotice from './held-form-notice.svelte';

function notice(entry: Record<string, boolean>, draftDirty = false, closed = false): string {
	return render(HeldFormNotice, { props: { entry, draftDirty, closed, onAccept: () => {} } }).body;
}

/** Text of the live region, without markup or hydration comments. */
function announced(html: string): string {
	const region = html.match(/<span[^>]*role="status"[^>]*>([\s\S]*?)<\/span>/);
	return (region?.[1] ?? 'no region')
		.replace(/<!--[\s\S]*?-->/g, '')
		.replace(/\s+/g, ' ')
		.trim();
}

describe('held form notice', () => {
	test('keeps an empty live region mounted while nothing is held', () => {
		const html = notice({});
		expect(announced(html)).toBe('');
		expect(html).not.toContain('<button');
	});

	test('says why the form is held and that loading discards what was typed', () => {
		const cases = [
			[{ stale: true }, m.embed_stale_notice()],
			[{ stale: true, refreshFailed: true }, m.embed_refresh_failed_notice()],
			[{ stale: true, unsubmittable: true }, m.embed_unsubmittable_notice()]
		] as const;
		for (const [entry, text] of cases) {
			expect(announced(notice(entry))).toBe(text);
			expect(announced(notice(entry, true))).toBe(`${text} ${m.embed_stale_discards()}`);
			expect(notice(entry)).toContain(m.embed_stale_reload());
		}
	});
});

test('on closed work says so and offers no reload that would lose what was typed', () => {
	const html = notice({ stale: true, unsubmittable: true }, true, true);
	expect(announced(html)).toBe(m.refusal_closed());
	expect(html).not.toContain('<button');
});

describe('Submit of a rendered form', () => {
	const form = (omitSubmit: boolean) =>
		render(SubmitContextFixture, { props: { omitSubmit } }).body;

	test('is there normally and gone when the form can no longer be submitted', () => {
		expect(form(false)).toContain('type="submit"');
		expect(form(true)).toContain('<input');
		expect(form(true)).not.toContain('type="submit"');
	});

	test('shows that the form is on its way after the first press', () => {
		const html = render(SubmitContextFixture, {
			props: { omitSubmit: false, submitting: true }
		}).body;
		expect(html).toContain(m.committing());
		expect(html).toContain('aria-busy="true"');
		expect(form(false)).not.toContain(m.committing());
	});
});

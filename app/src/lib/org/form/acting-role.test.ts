import { render } from 'svelte/server';
import { describe, expect, test } from 'vitest';

import * as m from '#lib/paraglide/messages.js';
import { overwriteGetLocale } from '#lib/paraglide/runtime.js';

import ActingRoleField from './acting-role-field.svelte';
import { ActingRoleChoice } from './acting-role.svelte.js';

const both = [
	{ slug: 'ins', name: 'Inspector' },
	{ slug: 'op', name: 'Operator' }
];

describe('ActingRoleChoice', () => {
	test('asks nothing, and names no role, unless the server offers several', () => {
		const choice = new ActingRoleChoice(() => undefined);
		expect(choice.choices).toEqual([]);
		choice.flagUnanswered();
		expect(choice.missing).toBe(false);
		expect(choice.role).toBeUndefined();
	});

	test('nothing is chosen at first, and submitting then is stopped with a message', () => {
		const choice = new ActingRoleChoice(() => both);
		expect(choice.role).toBeUndefined();
		expect(choice.missing).toBe(false);
		choice.flagUnanswered();
		expect(choice.missing).toBe(true);
		choice.pick('op');
		expect(choice.missing).toBe(false);
		choice.flagUnanswered();
		expect(choice.refusals).toBe(1);
		expect(choice.role).toBe('op');
	});

	test('forgets a pick the server no longer offers', () => {
		let offered = both;
		const choice = new ActingRoleChoice(() => offered);
		choice.pick('op');
		offered = [both[0]!, { slug: 'lab', name: 'Lab' }];
		expect(choice.role).toBeUndefined();
		expect(choice.unanswered).toBe(true);
	});
});

describe('acting role control', () => {
	const paint = (choice: ActingRoleChoice) => render(ActingRoleField, { props: { choice } }).body;

	test.each([
		['en', 'Acting as'],
		['it', 'Ruolo']
	] as const)('is a required radio group with role names (%s)', (locale, label) => {
		overwriteGetLocale(() => locale);
		const html = paint(new ActingRoleChoice(() => both));
		expect(html).toContain('role="radiogroup"');
		expect(html).toContain('aria-required="true"');
		expect(html).toContain(label);
		expect(html).toContain('Inspector');
		expect(html).toContain('Operator');
		expect(html.match(/type="radio"/g)).toHaveLength(2);
		expect(html).not.toMatch(/ checked[=\s>/]/);
		expect(html).not.toContain('role="alert"');
	});

	test('says on the control that a choice is missing', () => {
		overwriteGetLocale(() => 'en');
		const choice = new ActingRoleChoice(() => both);
		choice.flagUnanswered();
		const html = paint(choice);
		expect(html).toContain('aria-invalid="true"');
		expect(html).toContain(m.acting_as_missing());
	});

	test('is not there with nothing to choose', () => {
		expect(paint(new ActingRoleChoice(() => [both[0]!]))).not.toContain('radiogroup');
	});
});

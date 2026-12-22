import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { beforeEach, describe, expect, test } from 'vitest';

import { overwriteGetLocale } from '#lib/paraglide/runtime.js';

import * as m from '#lib/paraglide/messages.js';
import { hasRefusalText, isPageOutOfDate, refusalText } from './refusal-text.js';

const codes = [
	...readFileSync(join(process.cwd(), '../server/internal/org/refusal.go'), 'utf8').matchAll(
		/^\s*Code\w+\s+RefusalCode = "([^"]+)"/gm
	)
].map((match) => match[1]);

function said(locale: 'en' | 'it', ...args: Parameters<typeof refusalText>): string {
	overwriteGetLocale(() => locale);
	return refusalText(...args);
}

beforeEach(() => overwriteGetLocale(() => 'en'));

describe('every code of refusal.go', () => {
	test('is read from the Go source', () => {
		expect(codes.length).toBeGreaterThan(40);
		expect(codes).toContain('task-done');
	});

	test('has a text in both languages', () => {
		expect(codes.filter((code) => !hasRefusalText(code))).toEqual([]);
		expect(codes.filter((code) => said('en', code) === said('it', code))).toEqual([]);
	});
});

describe('refusalText', () => {
	test('an unknown code and one nobody can act on say the same', () => {
		expect(said('en', 'brand-new-code')).toBe(said('en', 'config-error'));
		expect(said('en', 'toString')).toBe(said('en', 'config-error'));
	});

	test('a File field is named by its label and row', () => {
		expect(said('en', 'file-too-many', { label: 'Reports', row: [2], max: 3 })).toMatch(
			/^Reports \(row 2\): .*3/
		);
		expect(said('it', 'file-required', { label: 'Referti', row: [1] })).toMatch(
			/^Referti \(riga 1\): /
		);
	});

	test('the roles are named where the page knows them', () => {
		const names: Record<string, string> = { qa: 'Quality' };
		expect(
			said('en', 'role-not-allowed', { roles: ['qa', 'lab'] }, (slug) => names[slug] ?? slug)
		).toContain('Quality, lab');
	});

	test.each(['not-ready', 'config-rule'])('%s shows what the Config wrote', (code) => {
		expect(said('it', code, { detail: 'Seal the visit' })).toBe('Seal the visit');
	});

	test('a Passport is named by its link', () => {
		expect(said('en', 'input-not-found', { link: 'https://x/01/1' })).toContain('https://x/01/1');
	});
});

describe('isPageOutOfDate', () => {
	test('what someone else changed is', () => {
		for (const code of ['task-done', 'closed', 'not-ready', 'data-changed']) {
			expect(isPageOutOfDate(code), code).toBe(true);
		}
	});

	test('a schema refusal about what the open form does not have is', () => {
		const about = (keyword: string) => ({ fields: [{ path: ['a'], keyword, params: {} }] });
		for (const keyword of ['enum', 'additionalProperties', 'required']) {
			expect(isPageOutOfDate('schema', about(keyword)), keyword).toBe(true);
		}
		expect(isPageOutOfDate('schema', about('minimum'))).toBe(false);
		for (const keyword of ['enum', 'additionalProperties', 'required']) {
			expect(said('en', 'schema', about(keyword)), keyword).toBe(
				m.refusal_schema_changed({}, { locale: 'en' })
			);
		}
		expect(said('it', 'schema', about('minimum'))).toBe(m.refusal_schema({}, { locale: 'it' }));
	});

	test('an empty choice list is said to be empty, not changed', () => {
		const empty = { path: ['a'], keyword: 'enum', params: { allowedValues: [] } };
		const added = { path: ['b'], keyword: 'required', params: {} };
		expect(isPageOutOfDate('schema', { fields: [empty] })).toBe(true);
		expect(said('en', 'schema', { fields: [empty] })).toBe(
			m.refusal_schema_empty({}, { locale: 'en' })
		);
		// The last choice may just have been taken, so the list is only empty for now.
		for (const [locale, atTheMoment] of [
			['en', 'at the moment'],
			['it', 'al momento']
		] as const) {
			expect(m.form_nothing_to_choose({}, { locale })).toContain(atTheMoment);
			const told = m.refusal_schema_empty({}, { locale });
			expect(told).toContain(atTheMoment);
			expect(told).toContain(m.embed_stale_reload({}, { locale }));
		}
		expect(said('en', 'schema', { fields: [empty, added] })).toBe(
			m.refusal_schema_changed({}, { locale: 'en' })
		);
	});

	test('what the person typed is not', () => {
		for (const code of ['invalid-value', 'file-required', 'connection', 'forbidden']) {
			expect(isPageOutOfDate(code), code).toBe(false);
		}
	});
});

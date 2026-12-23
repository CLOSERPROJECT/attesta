import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, test } from 'vitest';

import type { PassportCandidate } from '../input-candidates-port.js';
import {
	candidateIdentity,
	looksLikeDigitalLink,
	parsePassportInputOptions,
	pick,
	selectedLinks,
	unpick
} from './passport-input-model.js';

const single = parsePassportInputOptions({ kind: 'sample', field: 'sourceBatch', many: false })!;
const many = parsePassportInputOptions({
	kind: 'sample',
	field: 'references',
	many: true,
	max: 2,
	sources: ['lab-a/chain-collect']
})!;

describe('parsePassportInputOptions', () => {
	test('reads the Go projection and rejects anything else', () => {
		expect(many).toMatchObject({ many: true, max: 2, sources: ['lab-a/chain-collect'] });
		expect(single.max).toBeUndefined();
		expect(parsePassportInputOptions(undefined)).toBeNull();
		expect(parsePassportInputOptions({ kind: 'x' })).toBeNull();
	});
});

describe('pick / unpick', () => {
	test('single replaces and clears', () => {
		expect(pick(single, '/a', '/b').value).toBe('/b');
		expect(unpick(single, '/b', '/b')).toBeUndefined();
	});

	test('many appends once, up to max', () => {
		expect(pick(many, undefined, '/a').value).toEqual(['/a']);
		expect(pick(many, ['/a'], '/a').value).toEqual(['/a']);
		expect(pick(many, ['/a'], '/b').value).toEqual(['/a', '/b']);
		expect(pick(many, ['/a', '/b'], '/c')).toEqual({ value: ['/a', '/b'], refused: 'max' });
		expect(unpick(many, ['/a', '/b'], '/a')).toEqual(['/b']);
	});

	test('selectedLinks tolerates cleared and mistyped values', () => {
		expect(selectedLinks(undefined)).toEqual([]);
		expect(selectedLinks('')).toEqual([]);
		expect(selectedLinks(['/a', 3])).toEqual(['/a']);
	});
});

describe('candidateIdentity', () => {
	const c = {
		productName: 'Batch',
		subjectId: 'B1',
		lot: 'L1',
		org: 'lab-a',
		stream: 'chain-collect'
	} as PassportCandidate;

	test('names product, id, lot and issuer', () => {
		expect(candidateIdentity(c)).toBe('Batch · B1 · L1 · lab-a/chain-collect');
	});

	test('tells apart two Passports that differ only in id', () => {
		expect(candidateIdentity(c)).not.toBe(candidateIdentity({ ...c, subjectId: 'B2' }));
	});

	test('does not repeat the id', () => {
		expect(candidateIdentity({ ...c, productName: '' })).toBe('B1 · L1 · lab-a/chain-collect');
		expect(candidateIdentity({ ...c, lot: 'B1' })).toBe('Batch · B1 · lab-a/chain-collect');
	});
});

describe('widget wiring', () => {
	const read = (f: string) => readFileSync(join(import.meta.dirname, f), 'utf8');

	test('picker is registered in the theme and generic', () => {
		expect(read('form-theme.ts')).toContain('passportInputField: PassportInputField');
		const src = read('passport-input-field.svelte');
		expect(src).toContain("uiOption('passportInput')");
		expect(src).toContain('ScanDialog');
		expect(src).not.toMatch(/feragame|lab-a|chain-collect/);
	});
});

describe('looksLikeDigitalLink', () => {
	test('tells a pasted link from a search term', () => {
		expect(looksLikeDigitalLink('/01/09506000999012/10/B1/21/B1')).toBe(true);
		expect(looksLikeDigitalLink(' https://x.test/01/09506000999012/10/B1/21/B1 ')).toBe(true);
		expect(looksLikeDigitalLink('B1')).toBe(false);
		expect(looksLikeDigitalLink('lot 12')).toBe(false);
	});
});

import { describe, expect, test } from 'vitest';

import { chainRows } from './passport-chain-rows.js';

describe('chainRows', () => {
	test('labels, links and meta', () => {
		const rows = chainRows([
			{
				field: 'lots',
				org: 'lab-a',
				stream: 'chain-collect',
				subjectId: 'B1',
				label: 'Collected batch',
				digitalLink: '/01/1/10/B1/21/B1'
			},
			{
				org: 'lab-a',
				stream: 'chain-collect',
				subjectId: 'B2',
				label: '',
				digitalLink: '/01/1/10/B2/21/B2'
			}
		]);
		expect(rows).toEqual([
			{
				key: '/01/1/10/B1/21/B1#lots',
				href: '/01/1/10/B1/21/B1',
				label: 'Collected batch',
				meta: 'B1 · lab-a/chain-collect · lots'
			},
			{
				key: '/01/1/10/B2/21/B2#',
				href: '/01/1/10/B2/21/B2',
				label: 'B2',
				meta: 'lab-a/chain-collect'
			}
		]);
	});

	test('two Passports of one product differ by id, and are dated in the reader language', () => {
		const link = {
			org: 'o',
			stream: 's',
			label: 'Batch',
			issuedAt: '2026-01-15T12:00:00Z',
			digitalLink: '/x'
		};
		const [first, second] = chainRows(
			[
				{ ...link, subjectId: 'B1' },
				{ ...link, subjectId: 'B2' }
			],
			'it'
		);
		expect(first.meta).toMatch(/^B1 · 15 gen 2026, .+ · o\/s$/);
		expect(second.meta).toMatch(/^B2 · /);
	});

	test('the same Passport through two fields stays two keyed rows', () => {
		const link = { org: 'o', stream: 's', subjectId: 'B1', label: 'B1', digitalLink: '/x' };
		const keys = chainRows([
			{ ...link, field: 'a' },
			{ ...link, field: 'b' }
		]).map((r) => r.key);
		expect(new Set(keys).size).toBe(2);
	});
});

import { describe, expect, test, vi } from 'vitest';

import { createHttpPassportsPort } from './http-passports-port.js';
import { PassportsLoadError } from './passports-port.js';

describe('createHttpPassportsPort', () => {
	test('loads passports for stream instance', async () => {
		const fetchFn = vi.fn(async () =>
			Response.json({
				passports: [
					{
						subjectId: 'CO-1',
						label: 'Carico',
						issuedAt: '2026-11-04T14:00:00Z',
						digitalLink: '/01/1/10/a/21/CO-1'
					}
				]
			})
		);
		const port = createHttpPassportsPort({ fetch: fetchFn as unknown as typeof fetch });
		const got = await port.load({ stream: 'pv-recovery', instance: '261102-1' });
		expect(fetchFn).toHaveBeenCalledWith(
			'/api/org/passports?stream=pv-recovery&instance=261102-1',
			expect.objectContaining({ method: 'GET', credentials: 'include' })
		);
		expect(got.passports).toHaveLength(1);
		expect(got.passports[0]?.subjectId).toBe('CO-1');
	});

	test('carries inputs and usedIn, defaulting both to empty lists', async () => {
		const link = {
			field: 'lots',
			org: 'lab-a',
			stream: 'chain-collect',
			subjectId: 'B1',
			label: 'Collected batch',
			digitalLink: '/01/1/10/B1/21/B1'
		};
		const fetchFn = vi.fn(async () =>
			Response.json({
				passports: [
					{ subjectId: 'C1', label: 'Campaign', digitalLink: '/c', inputs: [link], usedIn: [link] },
					{ subjectId: 'C2', label: 'Older', digitalLink: '/d' }
				]
			})
		);
		const port = createHttpPassportsPort({ fetch: fetchFn as unknown as typeof fetch });
		const got = await port.load({ stream: 'blend', instance: 'C1' });
		expect(got.passports[0]?.inputs).toEqual([link]);
		expect(got.passports[0]?.usedIn).toEqual([link]);
		expect(got.passports[1]?.inputs).toEqual([]);
		expect(got.passports[1]?.usedIn).toEqual([]);
	});

	test('throws PassportsLoadError on non-OK', async () => {
		const fetchFn = vi.fn(async () => new Response('nope', { status: 500 }));
		const port = createHttpPassportsPort({ fetch: fetchFn as unknown as typeof fetch });
		await expect(port.load({ stream: 'pv-recovery', instance: 'x' })).rejects.toBeInstanceOf(
			PassportsLoadError
		);
	});
});

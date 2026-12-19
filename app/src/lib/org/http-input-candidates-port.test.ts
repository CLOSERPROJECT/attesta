import { describe, expect, test } from 'vitest';

import { createHttpInputCandidatesPort } from './http-input-candidates-port.js';
import { InputCandidatesHttpError } from './input-candidates-port.js';

const ref = { stream: 'chain-analyse', kind: 'sample', field: 'sourceBatch' };

function fakeFetch(status: number, body: unknown) {
	const calls: { url: string; init?: RequestInit }[] = [];
	const fn = (async (url: string, init?: RequestInit) => {
		calls.push({ url, init });
		return new Response(JSON.stringify(body), { status });
	}) as unknown as typeof fetch;
	return { fn, calls };
}

describe('http input candidates port', () => {
	test('list sends the declared input, search and cursor', async () => {
		const { fn, calls } = fakeFetch(200, { items: [{ digitalLink: '/a' }], next: 'c2' });
		const page = await createHttpInputCandidatesPort({ fetch: fn }).list(ref, {
			q: ' B1 ',
			cursor: 'c1'
		});
		const url = new URL(calls[0].url, 'http://x');
		expect(url.pathname).toBe('/api/org/input-candidates');
		expect(Object.fromEntries(url.searchParams)).toEqual({ ...ref, q: 'B1', cursor: 'c1' });
		expect(page.next).toBe('c2');
	});

	test('list surfaces a failed status', async () => {
		const { fn } = fakeFetch(400, {});
		await expect(createHttpInputCandidatesPort({ fetch: fn }).list(ref, {})).rejects.toBeInstanceOf(
			InputCandidatesHttpError
		);
	});

	test('resolve returns typed refusals (422) and candidates alike', async () => {
		const refusal = { error: { code: 'wrong-source', message: 'no' } };
		const { fn, calls } = fakeFetch(422, refusal);
		const res = await createHttpInputCandidatesPort({ fetch: fn }).resolve(ref, '/01/x');
		expect(res).toEqual(refusal);
		expect(JSON.parse(calls[0].init!.body as string)).toEqual({ ...ref, raw: '/01/x' });
	});
});

import { describe, expect, test, vi } from 'vitest';

import { createHttpQrResolvePort } from './http-qr-resolve-port.js';
import { QrResolveHttpError } from './qr-resolve-port.js';

describe('HttpQrResolvePort', () => {
	test('POST /api/org/qr-resolve sends stream (+ optional instance)', async () => {
		const fetchFn = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
			expect(String(input)).toBe(
				'/api/org/qr-resolve?stream=pv-recovery&instance=261102-1'
			);
			expect(init?.method).toBe('POST');
			expect(init?.credentials).toBe('include');
			expect(JSON.parse(String(init?.body))).toEqual({
				raw: 'https://plant.example/app/pv-recovery?entityId=P1'
			});
			return new Response(
				JSON.stringify({
					navigate: {
						jobId: 'line',
						jobInstanceId: 'L1',
						taskId: 'weigh',
						streamInstanceId: '261102-1'
					},
					seed: { palletId: 'P1' }
				}),
				{ status: 200, headers: { 'Content-Type': 'application/json' } }
			);
		});

		const port = createHttpQrResolvePort({ fetch: fetchFn });
		const got = await port.resolve(
			'https://plant.example/app/pv-recovery?entityId=P1',
			{ stream: 'pv-recovery', instance: '261102-1' }
		);
		expect(got.error).toBeUndefined();
		expect(got.navigate?.taskId).toBe('weigh');
		expect(got.seed?.palletId).toBe('P1');
		expect(fetchFn).toHaveBeenCalledOnce();
	});

	test('cold scan omits instance query param', async () => {
		const fetchFn = vi.fn(async (input: RequestInfo | URL) => {
			expect(String(input)).toBe('/api/org/qr-resolve?stream=pv-recovery');
			return new Response(
				JSON.stringify({
					navigate: {
						jobId: 'line',
						jobInstanceId: 'L1',
						taskId: 'weigh',
						streamInstanceId: '261102-1'
					},
					seed: {}
				}),
				{ status: 200 }
			);
		});
		const port = createHttpQrResolvePort({ fetch: fetchFn });
		await port.resolve('P1', { stream: 'pv-recovery' });
	});

	test('422 toastable error body is returned, not thrown', async () => {
		const fetchFn = vi.fn(
			async () =>
				new Response(
					JSON.stringify({
						error: {
							code: 'ineligible',
							message: 'Pallet not weighable (missing or already weighed)'
						}
					}),
					{ status: 422, headers: { 'Content-Type': 'application/json' } }
				)
		);
		const port = createHttpQrResolvePort({ fetch: fetchFn });
		const got = await port.resolve('missing', { stream: 'pv-recovery' });
		expect(got.navigate).toBeUndefined();
		expect(got.error?.code).toBe('ineligible');
		expect(got.error?.message).toContain('not weighable');
	});

	test('non-OK non-422 throws QrResolveHttpError', async () => {
		const fetchFn = vi.fn(async () => new Response('boom', { status: 500 }));
		const port = createHttpQrResolvePort({ fetch: fetchFn });
		await expect(
			port.resolve('x', { stream: 'pv-recovery' })
		).rejects.toBeInstanceOf(QrResolveHttpError);
	});
});

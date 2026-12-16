import { describe, expect, test, vi } from 'vitest';

import { createHttpTaskFormPort } from './http-task-form-port.js';
import { TaskFormError } from './task-form-port.js';
import type { TaskFormBundle } from './form/task-form-bundle.js';

const sample: TaskFormBundle = {
	jobId: 'intake',
	taskId: 'register',
	jobInstanceId: '',
	title: 'Register',
	surface: 'live',
	schema: { type: 'object' },
	uiSchema: {},
	initialData: {},
	chrome: [],
	chromeFieldIds: [],
	sealFieldIds: [],
	bindings: { domain: {} }
};

const scoped = { stream: 'pv-recovery', instance: 'T-1' };
const play = { stream: 'pv-recovery' };

describe('HttpTaskFormPort', () => {
	test('GET /api/org/task-form sends stream + instance with job/task', async () => {
		const fetchFn = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
			expect(String(input)).toBe(
				'/api/org/task-form?jobId=intake&taskId=register&stream=pv-recovery&instance=T-1'
			);
			expect(init?.method).toBe('GET');
			expect(init?.credentials).toBe('include');
			return new Response(JSON.stringify(sample), {
				status: 200,
				headers: { 'Content-Type': 'application/json' }
			});
		});

		const port = createHttpTaskFormPort({ fetch: fetchFn, baseUrl: '' });
		const got = await port.fetch({ ...scoped, jobId: 'intake', taskId: 'register' });
		expect(got.jobId).toBe('intake');
		expect(got.taskId).toBe('register');
		expect(got.jobInstanceId).toBe('');
		expect(fetchFn).toHaveBeenCalledOnce();
	});

	test('Play omits instance on the wire', async () => {
		const fetchFn = vi.fn(async (input: RequestInfo | URL) => {
			expect(String(input)).toBe(
				'/api/org/task-form?jobId=intake&taskId=truckArrive&stream=pv-recovery'
			);
			return new Response(JSON.stringify(sample), { status: 200 });
		});
		const port = createHttpTaskFormPort({ fetch: fetchFn });
		await port.fetch({ ...play, jobId: 'intake', taskId: 'truckArrive' });
	});

	test('stamps org from page URL search under preview', async () => {
		const fetchFn = vi.fn(async (input: RequestInfo | URL) => {
			expect(String(input)).toBe(
				'/api/org/task-form?jobId=intake&taskId=truckArrive&stream=pv-recovery&org=feragame'
			);
			return new Response(JSON.stringify(sample), { status: 200 });
		});
		const port = createHttpTaskFormPort({ fetch: fetchFn, pageSearch: '?org=feragame' });
		await port.fetch({ ...play, jobId: 'intake', taskId: 'truckArrive' });
	});

	test('BootPreview sends preview=1 without instance', async () => {
		const fetchFn = vi.fn(async (input: RequestInfo | URL) => {
			expect(String(input)).toBe(
				'/api/org/task-form?jobId=lot_processing&taskId=startLot&jobInstanceId=new&stream=pv-recovery&preview=1'
			);
			return new Response(JSON.stringify(sample), { status: 200 });
		});
		const port = createHttpTaskFormPort({ fetch: fetchFn });
		await port.fetch({
			stream: 'pv-recovery',
			preview: true,
			jobId: 'lot_processing',
			taskId: 'startLot',
			jobInstanceId: 'new'
		});
	});

	test('BootPreview stamps org + preview=1 from page search', async () => {
		const fetchFn = vi.fn(async (input: RequestInfo | URL) => {
			expect(String(input)).toBe(
				'/api/org/task-form?jobId=intake&taskId=register&jobInstanceId=new&stream=pv-recovery&preview=1&org=feragame'
			);
			return new Response(JSON.stringify(sample), { status: 200 });
		});
		const port = createHttpTaskFormPort({ fetch: fetchFn, pageSearch: '?org=feragame&preview=1' });
		await port.fetch({
			stream: 'pv-recovery',
			preview: true,
			jobId: 'intake',
			taskId: 'register',
			jobInstanceId: 'new'
		});
	});

	test('sends empty jobInstanceId and new for provisional wire shapes', async () => {
		const urls: string[] = [];
		const fetchFn = vi.fn(async (input: RequestInfo | URL) => {
			urls.push(String(input));
			return new Response(JSON.stringify(sample), { status: 200 });
		});
		const port = createHttpTaskFormPort({ fetch: fetchFn });

		await port.fetch({
			...scoped,
			jobId: 'intake',
			taskId: 'register',
			jobInstanceId: ''
		});
		await port.fetch({
			...scoped,
			jobId: 'intake',
			taskId: 'register',
			jobInstanceId: 'new'
		});

		expect(urls).toEqual([
			'/api/org/task-form?jobId=intake&taskId=register&jobInstanceId=&stream=pv-recovery&instance=T-1',
			'/api/org/task-form?jobId=intake&taskId=register&jobInstanceId=new&stream=pv-recovery&instance=T-1'
		]);
	});

	test('sends real jobInstanceId for active Task mount', async () => {
		const fetchFn = vi.fn(async (input: RequestInfo | URL) => {
			expect(String(input)).toBe(
				'/api/org/task-form?jobId=intake&taskId=codiceFir&jobInstanceId=NIR-261019-NO-1&stream=pv-recovery&instance=T-1'
			);
			return new Response(
				JSON.stringify({
					...sample,
					taskId: 'codiceFir',
					jobInstanceId: 'NIR-261019-NO-1',
					title: 'Codice FIR',
					sealFieldIds: ['codiceFir']
				}),
				{ status: 200 }
			);
		});
		const port = createHttpTaskFormPort({ fetch: fetchFn });
		const got = await port.fetch({
			...scoped,
			jobId: 'intake',
			taskId: 'codiceFir',
			jobInstanceId: 'NIR-261019-NO-1'
		});
		expect(got.taskId).toBe('codiceFir');
		expect(got.jobInstanceId).toBe('NIR-261019-NO-1');
	});

	test('rejects /api/runs-shaped URLs', async () => {
		const fetchFn = vi.fn(async (input: RequestInfo | URL) => {
			const url = String(input);
			expect(url).not.toContain('/api/runs');
			expect(url).toBe(
				'https://host.example/api/org/task-form?jobId=intake&taskId=register&stream=pv-recovery&instance=T-1'
			);
			return new Response(JSON.stringify(sample), { status: 200 });
		});
		const port = createHttpTaskFormPort({
			fetch: fetchFn,
			baseUrl: 'https://host.example'
		});
		await port.fetch({ ...scoped, jobId: 'intake', taskId: 'register' });
	});

	test('non-OK response becomes TaskFormError', async () => {
		const fetchFn = vi.fn(async () => new Response('forbidden', { status: 403 }));
		const port = createHttpTaskFormPort({ fetch: fetchFn });
		await expect(
			port.fetch({
				...scoped,
				jobId: 'intake',
				taskId: 'palletWeight',
				jobInstanceId: 'x'
			})
		).rejects.toBeInstanceOf(TaskFormError);
		await expect(
			port.fetch({
				...scoped,
				jobId: 'intake',
				taskId: 'palletWeight',
				jobInstanceId: 'x'
			})
		).rejects.toMatchObject({ status: 403, message: 'forbidden' });
	});
});

describe('HttpTaskFormPort.peekNumbering', () => {
	test('POST draft to /api/org/task-form/numbering', async () => {
		const fetchFn = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
			expect(String(input)).toBe(
				'/api/org/task-form/numbering?jobId=intake&taskId=register&stream=pv-recovery&instance=T-1'
			);
			expect(init?.method).toBe('POST');
			expect(init?.credentials).toBe('include');
			expect(JSON.parse(String(init?.body))).toEqual({ draft: { client: 'CO' } });
			return new Response(JSON.stringify({ numbering: { lot: 3 } }), {
				status: 200,
				headers: { 'Content-Type': 'application/json' }
			});
		});
		const port = createHttpTaskFormPort({ fetch: fetchFn });
		const got = await port.peekNumbering(
			{ ...scoped, jobId: 'intake', taskId: 'register' },
			{ client: 'CO' }
		);
		expect(got).toEqual({ lot: 3 });
	});

	test('omitted numbering yields undefined', async () => {
		const fetchFn = vi.fn(
			async () =>
				new Response(JSON.stringify({}), {
					status: 200,
					headers: { 'Content-Type': 'application/json' }
				})
		);
		const port = createHttpTaskFormPort({ fetch: fetchFn });
		const got = await port.peekNumbering(
			{ ...play, jobId: 'intake', taskId: 'weightCheck' },
			{}
		);
		expect(got).toBeUndefined();
	});

	test('empty numbering map yields empty object (omit vs empty)', async () => {
		const fetchFn = vi.fn(
			async () =>
				new Response(JSON.stringify({ numbering: {} }), {
					status: 200,
					headers: { 'Content-Type': 'application/json' }
				})
		);
		const port = createHttpTaskFormPort({ fetch: fetchFn });
		const got = await port.peekNumbering(
			{ ...scoped, jobId: 'intake', taskId: 'register' },
			{}
		);
		expect(got).toEqual({});
	});
});

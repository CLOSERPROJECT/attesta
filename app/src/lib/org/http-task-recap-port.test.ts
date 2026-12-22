import { describe, expect, test, vi } from 'vitest';

import { createHttpTaskRecapPort } from './http-task-recap-port.js';
import { TaskRecapError } from './task-recap-port.js';

const sampleRow = {
	key: 'lot-1',
	cells: { client: 'NO' },
	submissionId: '2026-10-29T15:00:00Z',
	timestamp: '2026-10-29T15:00:00Z',
	userId: 'ada',
	userName: 'Ada',
	links: [{ label: 'Stampa', url: 'blob:labels', action: 'link' }]
};

const sampleTable = {
	mode: 'entity' as const,
	columns: [
		{ key: 'client', title: 'Cliente' },
		{ key: 'numeroFir', title: 'Numero FIR' }
	],
	rows: [sampleRow]
};

describe('HttpTaskRecapPort', () => {
	test('sends stream + instance with flat address; normalizes missing links', async () => {
		const fetchFn = vi.fn(async (input: RequestInfo | URL) => {
			expect(String(input)).toBe(
				'/api/org/task-recap?jobId=intake&taskId=truckArrive&jobInstanceId=T1&stream=pv-recovery&instance=261102-1'
			);
			return new Response(
				JSON.stringify({
					mode: 'submission',
					columns: [{ key: 'date', title: 'Date' }],
					rows: [
						{
							key: '2026-10-29T15:00:00Z',
							cells: { date: '2026-10-19' },
							submissionId: '2026-10-29T15:00:00Z',
							timestamp: '2026-10-29T15:00:00Z',
							userId: 'ada',
							userName: 'Ada',
							roleName: 'Operator'
						}
					]
				}),
				{ status: 200 }
			);
		});
		const port = createHttpTaskRecapPort({ fetch: fetchFn });
		const got = await port.fetch({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			taskId: 'truckArrive',
			jobInstanceId: 'T1'
		});
		expect(got.mode).toBe('submission');
		expect(got.rows).toHaveLength(1);
		expect(got.rows[0]?.links).toBeUndefined();
		expect(got.rows[0]?.roleName).toBe('Operator');
		expect(got.rows[0]?.cells.date).toBe('2026-10-19');
		expect(got.columns[0]?.title).toBe('Date');
		expect(got.total).toBe(1);
		expect(got.offset).toBe(0);
		expect(got.limit).toBe(1);
	});

	test('reads the titles and the order of nested properties', async () => {
		const columns = [
			{
				key: 'panels',
				title: 'Panels',
				titles: { shot: 'Photo', 'site.kg': 'Peso', bad: 1 },
				order: ['shot', 'site', 1]
			},
			{ key: 'note', title: 'Note', titles: null },
			{ key: 'ok', title: 'OK', format: 'check' }
		];
		const port = createHttpTaskRecapPort({
			fetch: async () => new Response(JSON.stringify({ ...sampleTable, columns }), { status: 200 })
		});
		const got = await port.fetch({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			taskId: 'register',
			jobInstanceId: 'T1'
		});
		expect(got.columns).toEqual([
			{
				key: 'panels',
				title: 'Panels',
				titles: { shot: 'Photo', 'site.kg': 'Peso' },
				order: ['shot', 'site']
			},
			{ key: 'note', title: 'Note' },
			{ key: 'ok', title: 'OK', format: 'check' }
		]);
	});

	test('sends offset but never limit, and reads total + offset + limit for a page', async () => {
		const fetchFn = vi.fn(async (input: RequestInfo | URL) => {
			const url = new URL(String(input), 'http://x');
			expect(url.searchParams.has('limit')).toBe(false);
			expect(url.searchParams.get('offset')).toBe('14');
			return new Response(JSON.stringify({ ...sampleTable, total: 23, offset: 14, limit: 7 }), {
				status: 200
			});
		});
		const port = createHttpTaskRecapPort({ fetch: fetchFn });
		const got = await port.fetch({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			taskId: 'register',
			jobInstanceId: 'T1',
			offset: 14
		});
		expect(fetchFn).toHaveBeenCalledOnce();
		expect(got.rows).toHaveLength(1);
		expect(got.total).toBe(23);
		expect(got.offset).toBe(14);
		expect(got.limit).toBe(7);
	});

	test('parses entity table with links', async () => {
		const fetchFn = vi.fn(
			async () =>
				new Response(
					JSON.stringify({
						mode: 'entity',
						columns: sampleTable.columns,
						rows: [
							{
								...sampleRow,
								key: 'lot-a',
								cells: { client: 'CO' },
								links: [{ label: 'A', url: 'blob:a', action: 'link' }]
							},
							{
								...sampleRow,
								key: 'lot-b',
								cells: { client: 'DA' },
								submissionId: '2026-10-29T16:00:00Z',
								timestamp: '2026-10-29T16:00:00Z',
								links: [{ label: 'B', url: 'blob:b', action: 'link' }]
							}
						]
					}),
					{ status: 200 }
				)
		);
		const port = createHttpTaskRecapPort({ fetch: fetchFn });
		const got = await port.fetch({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			taskId: 'register',
			jobInstanceId: 'T1'
		});
		expect(got.mode).toBe('entity');
		expect(got.rows).toHaveLength(2);
		expect(got.rows[0]?.cells.client).toBe('CO');
		expect(got.rows[1]?.cells.client).toBe('DA');
		expect(got.rows[0]?.links?.[0]?.url).toBe('blob:a');
		expect(got.rows[1]?.links?.[0]?.url).toBe('blob:b');
	});

	test('parses format and scope from entity table', async () => {
		const fetchFn = vi.fn(
			async () =>
				new Response(
					JSON.stringify({
						mode: 'entity',
						scope: {
							field: 'material',
							active: 'plastic',
							options: [
								{ key: 'plastic', label: 'Plastica', count: 3, palette: 'orange' },
								{ key: 'glass', label: 'Vetro', count: 0, palette: 'cyan' },
								{ key: 'zz', label: 'Extra', count: 1, palette: '#ff0000' }
							]
						},
						columns: [
							{ key: 'material', title: 'Materiale' },
							{ key: 'incomplete', title: 'Incompleto', format: 'check' }
						],
						rows: [
							{
								...sampleRow,
								key: 'c1',
								cells: { material: 'Plastica', incomplete: true }
							}
						]
					}),
					{ status: 200 }
				)
		);
		const port = createHttpTaskRecapPort({ fetch: fetchFn });
		const got = await port.fetch({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'lot_processing',
			taskId: 'containerReg',
			jobInstanceId: 'L1',
			scope: 'plastic'
		});
		expect(got.scope).toEqual({
			field: 'material',
			active: 'plastic',
			options: [
				{ key: 'plastic', label: 'Plastica', count: 3, palette: 'orange' },
				{ key: 'glass', label: 'Vetro', count: 0, palette: 'cyan' },
				{ key: 'zz', label: 'Extra', count: 1 }
			]
		});
		expect(got.columns[1]?.format).toBe('check');
		expect(got.rows[0]?.cells.incomplete).toBe(true);
		expect(String((fetchFn.mock.calls as unknown as [string][])[0]?.[0])).toContain(
			'scope=plastic'
		);
	});

	test('omits unknown column format so one bad column does not blank the table', async () => {
		const fetchFn = vi.fn(
			async () =>
				new Response(
					JSON.stringify({
						mode: 'entity',
						columns: [
							{ key: 'material', title: 'Materiale', format: 'badge' },
							{ key: 'incomplete', title: 'Incompleto', format: 'check' },
							{ key: 'qty', title: 'Qty', format: '' }
						],
						rows: [sampleRow]
					}),
					{ status: 200 }
				)
		);
		const port = createHttpTaskRecapPort({ fetch: fetchFn });
		const got = await port.fetch({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'lot_processing',
			taskId: 'containerReg',
			jobInstanceId: 'L1'
		});
		expect(got.columns).toEqual([
			{ key: 'material', title: 'Materiale' },
			{ key: 'incomplete', title: 'Incompleto', format: 'check' },
			{ key: 'qty', title: 'Qty' }
		]);
	});

	test('rejects body without mode/rows', async () => {
		const fetchFn = vi.fn(
			async () =>
				new Response(JSON.stringify({ items: [sampleRow] }), {
					status: 200,
					headers: { 'Content-Type': 'application/json' }
				})
		);
		const port = createHttpTaskRecapPort({ fetch: fetchFn });
		await expect(
			port.fetch({
				stream: 'pv-recovery',
				instance: '261102-1',
				jobId: 'intake',
				taskId: 'register',
				jobInstanceId: 'T1'
			})
		).rejects.toMatchObject({
			name: 'TaskRecapError',
			status: 500
		} satisfies Partial<TaskRecapError>);
	});

	test('maps non-OK to TaskRecapError', async () => {
		const fetchFn = vi.fn(async () => new Response('task recap not found', { status: 404 }));
		const port = createHttpTaskRecapPort({ fetch: fetchFn });
		await expect(
			port.fetch({
				stream: 'pv-recovery',
				instance: '261102-1',
				jobId: 'intake',
				taskId: 'register',
				jobInstanceId: 'T1'
			})
		).rejects.toMatchObject({
			name: 'TaskRecapError',
			status: 404
		} satisfies Partial<TaskRecapError>);
	});

	test('a platform admin reads the Organization of the page', async () => {
		const fetchFn = vi.fn(async (_: RequestInfo | URL) => new Response('', { status: 404 }));
		const port = createHttpTaskRecapPort({ fetch: fetchFn, pageSearch: '?org=acme&task=x' });
		const req = { stream: 's', instance: 'i', jobId: 'j', taskId: 't', jobInstanceId: 'i' };
		await port.fetch(req).catch(() => {});
		expect(String(fetchFn.mock.calls[0][0])).toContain('&org=acme');
	});
});

import { describe, expect, test, vi } from 'vitest';

import * as m from '#lib/paraglide/messages.js';

import { CommitDomainError } from './commit-port.js';
import {
	createHttpCommitDomainPort,
	parseCommitResult,
	parseSubmissionCounts
} from './http-commit-port.js';
import { emptyWorklist } from './types.js';

const sampleResult = {
	org: 'feragame',
	jobInstanceId: 'NIR-261019-NO-1',
	navigation: 'task' as const,
	worklist: {
		jobs: [
			{
				jobId: 'intake',
				canStart: true,
				repeatable: true,
				taskIds: ['register', 'codiceFir'],
				tasks: [],
				instances: [
					{
						id: 'NIR-261019-NO-1',
						label: 'NIR-261019-NO-1',
						tasks: { register: 'done' as const, codiceFir: 'active' as const }
					}
				]
			},
			{
				jobId: 'line',
				canStart: false,
				repeatable: true,
				taskIds: ['shift'],
				tasks: [],
				instances: []
			}
		]
	},
	nextTaskFormBundle: {
		jobId: 'intake',
		taskId: 'codiceFir',
		jobInstanceId: 'NIR-261019-NO-1',
		title: 'Codice FIR',
		surface: 'live' as const,
		schema: { type: 'object' },
		uiSchema: {},
		initialData: {},
		chrome: [],
		chromeFieldIds: [],
		sealFieldIds: ['codiceFir'],
		bindings: { domain: {} }
	},
	links: [{ label: 'Stampa etichette', url: 'blob:labels', action: 'link' as const }]
};

describe('parseSubmissionCounts', () => {
	test('keeps finite taskId→N; drops empty / invalid', () => {
		expect(parseSubmissionCounts(undefined)).toBeUndefined();
		expect(parseSubmissionCounts({})).toBeUndefined();
		expect(parseSubmissionCounts({ start: 1, repeat: 3 })).toEqual({
			start: 1,
			repeat: 3
		});
		expect(parseSubmissionCounts({ bad: 'x', ok: 2 })).toEqual({ ok: 2 });
	});
});

describe('HttpCommitDomainPort', () => {
	test('parses submissionId as Domain Submission timestamp', () => {
		const got = parseCommitResult({
			...sampleResult,
			submissionId: '2026-11-13T12:00:01Z'
		});
		expect(got.submissionId).toBe('2026-11-13T12:00:01Z');
		expect(parseCommitResult(sampleResult).submissionId).toBeUndefined();
		expect(parseCommitResult({ ...sampleResult, submissionId: 12 }).submissionId).toBeUndefined();
	});

	test('parses revision only when it is a non-negative integer', () => {
		expect(parseCommitResult({ ...sampleResult, revision: 4 }).revision).toBe(4);
		expect(parseCommitResult(sampleResult).revision).toBeUndefined();
		for (const revision of ['4', -1, 1.5]) {
			const got = parseCommitResult({ ...sampleResult, revision });
			expect(got.revision).toBeUndefined();
			expect('revision' in got).toBe(false);
		}
	});

	test('Commit worklist preserves instance submissionCounts', () => {
		const got = parseCommitResult({
			...sampleResult,
			worklist: {
				jobs: [
					{
						jobId: 'session',
						canStart: false,
						repeatable: true,
						taskIds: ['repeat'],
						tasks: [{ id: 'repeat', title: 'Repeat', roles: ['operator'], submit: 'many' }],
						instances: [
							{
								id: 'S1',
								label: 'Session',
								tasks: { repeat: 'todo' },
								submissionCounts: { repeat: 2 }
							}
						]
					}
				]
			}
		});
		expect(got.worklist.jobs[0].instances[0].submissionCounts).toEqual({ repeat: 2 });
	});

	test('POST /api/org/commit sends stream + instance query with body', async () => {
		const fetchFn = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
			expect(String(input)).toBe('/api/org/commit?stream=pv-recovery&instance=261102-1');
			expect(init?.method).toBe('POST');
			expect(init?.credentials).toBe('include');
			expect(JSON.parse(String(init?.body))).toEqual({
				taskPath: 'intake/register',
				jobInstanceId: 'NIR-261019-NO-1',
				value: { client: 'NO', palletCount: 1 },
				mint: { kind: 'none' }
			});
			return new Response(JSON.stringify(sampleResult), {
				status: 200,
				headers: { 'Content-Type': 'application/json' }
			});
		});

		const port = createHttpCommitDomainPort({ fetch: fetchFn, baseUrl: '' });
		const got = await port.commit({
			stream: 'pv-recovery',
			instance: '261102-1',
			taskPath: 'intake/register',
			jobInstanceId: 'NIR-261019-NO-1',
			value: { client: 'NO', palletCount: 1 },
			mint: { kind: 'none' }
		});
		expect(got.org).toBe('feragame');
		expect(got.jobInstanceId).toBe('NIR-261019-NO-1');
		expect(got.navigation).toBe('task');
		expect(got.continueNavigation).toBeNull();
		expect(got.worklist).toEqual(sampleResult.worklist);
		expect(got.nextTaskFormBundle).toEqual(sampleResult.nextTaskFormBundle);
		expect(got.links).toEqual(sampleResult.links);
		expect(fetchFn).toHaveBeenCalledOnce();
	});

	test('sends the picked role in the Commit body', async () => {
		let body: Record<string, unknown> = {};
		const fetchFn = vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
			body = JSON.parse(String(init?.body));
			return new Response(JSON.stringify(sampleResult), { status: 200 });
		});
		const port = createHttpCommitDomainPort({ fetch: fetchFn, baseUrl: '' });
		await port.commit({
			stream: 'pv-recovery',
			taskPath: 'intake/register',
			jobInstanceId: '',
			value: {},
			role: 'op'
		});
		expect(body.role).toBe('op');
	});

	test('normalizes missing links/worklist/navigation/bundle', async () => {
		const {
			links: _l,
			worklist: _w,
			navigation: _nav,
			nextTaskFormBundle: _n,
			...withoutHttp
		} = sampleResult;
		const fetchFn = vi.fn(
			async () =>
				new Response(JSON.stringify(withoutHttp), {
					status: 200,
					headers: { 'Content-Type': 'application/json' }
				})
		);
		const port = createHttpCommitDomainPort({ fetch: fetchFn });
		const got = await port.commit({
			stream: 'pv-recovery',
			instance: '261102-1',
			taskPath: 'intake/codiceFir',
			jobInstanceId: 'NIR-261019-NO-1',
			value: { codiceFir: 'FIR-1' },
			mint: { kind: 'none' }
		});
		expect(got.links).toEqual([]);
		expect(got.worklist).toEqual(emptyWorklist());
		expect(got.navigation).toBe('home');
		expect(got.continueNavigation).toBeNull();
		expect(got.nextTaskFormBundle).toBeNull();
	});

	test('parses stay + continueNavigation from Commit wire', async () => {
		const fetchFn = vi.fn(
			async () =>
				new Response(
					JSON.stringify({
						...sampleResult,
						navigation: 'stay',
						continueNavigation: 'overview',
						nextTaskFormBundle: null
					}),
					{ status: 200, headers: { 'Content-Type': 'application/json' } }
				)
		);
		const port = createHttpCommitDomainPort({ fetch: fetchFn });
		const got = await port.commit({
			stream: 'pv-recovery',
			instance: '261102-1',
			taskPath: 'intake/lots/lots-1/register',
			jobInstanceId: 'T1',
			value: { lotId: 'L1' },
			mint: { kind: 'none' }
		});
		expect(got.navigation).toBe('stay');
		expect(got.continueNavigation).toBe('home');
	});

	test('Play startingNew sends stream without instance', async () => {
		const fetchFn = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
			expect(String(input)).toBe('/api/org/commit?stream=pv-recovery');
			expect(JSON.parse(String(init?.body))).toEqual({
				taskPath: 'intake/truckArrive',
				jobInstanceId: '',
				value: { plate: 'AB' },
				mint: { kind: 'startingNew' }
			});
			return new Response(JSON.stringify(sampleResult), {
				status: 200,
				headers: { 'Content-Type': 'application/json' }
			});
		});
		const port = createHttpCommitDomainPort({ fetch: fetchFn });
		await port.commit({
			stream: 'pv-recovery',
			taskPath: 'intake/truckArrive',
			jobInstanceId: '',
			value: { plate: 'AB' },
			mint: { kind: 'startingNew' }
		});
	});

	test('rejects /api/runs-shaped URLs', async () => {
		const fetchFn = vi.fn(async (input: RequestInfo | URL) => {
			const url = String(input);
			expect(url).not.toContain('/api/runs');
			expect(url).toBe('https://host.example/api/org/commit?stream=pv-recovery&instance=261102-1');
			return new Response(JSON.stringify(sampleResult), { status: 200 });
		});
		const port = createHttpCommitDomainPort({
			fetch: fetchFn,
			baseUrl: 'https://host.example'
		});
		await port.commit({
			stream: 'pv-recovery',
			instance: '261102-1',
			taskPath: 'intake/codiceFir',
			jobInstanceId: 'NIR-261019-NO-1',
			value: { codiceFir: 'FIR-1' }
		});
	});

	test('403 becomes CommitDomainError without parsing a Domain body', async () => {
		const fetchFn = vi.fn(async () => new Response('forbidden', { status: 403 }));
		const port = createHttpCommitDomainPort({ fetch: fetchFn });
		await expect(
			port.commit({
				stream: 'pv-recovery',
				instance: 'x',
				taskPath: 'intake/register',
				jobInstanceId: 'x',
				value: {}
			})
		).rejects.toBeInstanceOf(CommitDomainError);
		await expect(
			port.commit({
				stream: 'pv-recovery',
				instance: 'x',
				taskPath: 'intake/register',
				jobInstanceId: 'x',
				value: {}
			})
		).rejects.toMatchObject({
			status: 403,
			code: 'forbidden',
			message: m.refusal_forbidden()
		});
	});

	test('a body over the limit is said in the language of the person, whoever refused it', async () => {
		for (const body of ['the request is too large: …', '<html>proxy</html>']) {
			const fetchFn = vi.fn(async () => new Response(body, { status: 413 }));
			const port = createHttpCommitDomainPort({ fetch: fetchFn });
			const req = { stream: 's', instance: 'i', taskPath: 'j/t', jobInstanceId: 'i', value: {} };
			await expect(port.commit(req)).rejects.toMatchObject({
				status: 413,
				message: m.commit_too_large()
			});
		}
	});

	test('no answer at all is a refusal too', async () => {
		const fetchFn = vi.fn(async () => {
			throw new TypeError('Failed to fetch');
		});
		const port = createHttpCommitDomainPort({ fetch: fetchFn });
		const req = { stream: 's', instance: 'i', taskPath: 'j/t', jobInstanceId: 'i', value: {} };
		await expect(port.commit(req)).rejects.toMatchObject({
			status: 0,
			code: 'connection',
			message: m.refusal_connection()
		});
	});

	test('a success answer cut off mid-body is a lost connection, not a JSON error', async () => {
		const cut = new ReadableStream({
			start: (c) => {
				c.enqueue(new TextEncoder().encode('{"org":"fer'));
				c.error(new TypeError('network error'));
			}
		});
		const port = createHttpCommitDomainPort({ fetch: async () => new Response(cut) });
		await expect(
			port.commit({ stream: 's', taskPath: 'a.b', jobInstanceId: 'x', value: {} })
		).rejects.toMatchObject({
			status: 200,
			code: 'connection',
			message: m.refusal_connection()
		});
	});

	test.each([
		[
			'{"code":"not-ready","message":"This Task is not ready yet.","detail":"Seal the visit"}',
			{ code: 'not-ready', message: 'Seal the visit', details: { detail: 'Seal the visit' } }
		],
		[
			'{"code":"file-too-many","message":"Reports: too many files","label":"Reports","row":[1],"max":2}',
			{
				code: 'file-too-many',
				message: `Reports (row 1): ${m.refusal_file_too_many({ max: 2 })}`,
				details: { label: 'Reports', row: [1], max: 2 }
			}
		]
	])('a refusal keeps its code and details: %s', async (body, refused) => {
		const fetchFn = vi.fn(async () => new Response(body, { status: 403 }));
		const port = createHttpCommitDomainPort({ fetch: fetchFn });
		const req = { stream: 's', instance: 'i', taskPath: 'j/t', jobInstanceId: 'i', value: {} };
		await expect(port.commit(req)).rejects.toMatchObject({ status: 403, ...refused });
	});

	test('keeps the places of a schema refusal, and only those it can read', async () => {
		const body = JSON.stringify({
			code: 'schema',
			message: 'the data does not fit the form',
			fields: [
				{ path: ['rows', 0, 'weight'], keyword: 'minimum', params: { limit: 0 } },
				{ path: 'weight', keyword: 'minimum' },
				{ path: ['weight'], keyword: 7 },
				{ path: [-1], keyword: 'type' },
				null,
				{ path: [], keyword: 'required', params: 'x' }
			],
			row: 'first',
			field: [1]
		});
		const fetchFn = vi.fn(async () => new Response(body, { status: 400 }));
		const port = createHttpCommitDomainPort({ fetch: fetchFn });
		const req = { stream: 's', instance: 'i', taskPath: 'j/t', jobInstanceId: 'i', value: {} };
		const refused = await port.commit(req).catch((err: unknown) => err);
		expect((refused as CommitDomainError).details).toEqual({
			fields: [
				{ path: ['rows', 0, 'weight'], keyword: 'minimum', params: { limit: 0 } },
				{ path: [], keyword: 'required', params: {} }
			]
		});
	});
});

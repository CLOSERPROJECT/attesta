import { describe, expect, test, vi } from 'vitest';

import type { DomainEventsPort } from '../domain-events-port.js';
import { draftAddressForTask } from '../drafts.js';
import type { TaskFormBundle } from '../form/task-form-bundle.js';
import { OrgSession, type CommitObserver } from '../session.svelte.js';
import { normalizeTaskAddress, taskAddressKey } from '../task-address.js';
import type { TimelineLoadQuery, TimelinePort } from '../timeline/timeline-port.js';
import type { TimelineView } from '../timeline/types.js';
import { BoardEmbedOpen } from './board-embed-open.svelte.js';
import { createBoardFormCache } from './board-form-cache.svelte.js';
import { createBoardRecapCache } from './board-recap-cache.svelte.js';
import { boardScopeKey, createBoardSession, type BoardScope } from './board-session.svelte.js';
import { BoardTimelineModel } from './board-timeline-model.svelte.js';
import type { BoardTaskFocus } from './board-url.js';

function bootView(stream = 'pv-recovery'): TimelineView {
	return {
		stream,
		instance: '',
		mode: 'boot',
		label: stream,
		status: 'active',
		steps: [
			{
				stepId: '1',
				title: 'Intake',
				substepCount: 1,
				expanded: true,
				substeps: [
					{
						substepId: 'intake.truckArrive',
						title: 'Truck arrive',
						status: 'available',
						orgActionable: true,
						href: `/app/${stream}/new/intake/new/truckArrive`
					}
				]
			}
		]
	};
}

function instanceView(
	stream = 'pv-recovery',
	instance = '261102-1',
	revision?: number
): TimelineView {
	return {
		stream,
		instance,
		mode: 'instance',
		label: 'Camion',
		status: 'active',
		...(revision !== undefined ? { revision } : {}),
		steps: [
			{
				stepId: '1',
				title: 'Intake',
				substepCount: 1,
				expanded: true,
				substeps: [
					{
						substepId: 'intake.register',
						title: 'Register',
						status: 'available',
						orgActionable: true,
						href: `/app/${stream}/i/${instance}/intake/${instance}/register`
					}
				]
			}
		]
	};
}

function fakeTimeline(
	impl: (query: TimelineLoadQuery) => Promise<TimelineView>
): TimelinePort & { loads: TimelineLoadQuery[] } {
	const loads: TimelineLoadQuery[] = [];
	return {
		loads,
		async load(query) {
			loads.push(query);
			return impl(query);
		}
	};
}

function harness(
	scope: BoardScope,
	timeline: TimelinePort,
	extras: {
		formFetch?: ReturnType<typeof vi.fn>;
		dropSeededDraft?: ReturnType<typeof vi.fn>;
	} = {}
) {
	const formFetch =
		extras.formFetch ??
		vi.fn(async () => {
			throw new Error('unexpected form fetch');
		});
	const formCache = createBoardFormCache({
		taskForm: { fetch: formFetch }
	});
	const recapCache = createBoardRecapCache({
		taskRecap: {
				fetch: vi.fn(async () => ({
					mode: 'submission' as const,
					columns: [],
					rows: []
				}))
			}
	});
	const model = new BoardTimelineModel({
		syncUrl: () => {},
		embedOpen: new BoardEmbedOpen()
	});
	const navigateToInstance = vi.fn(async () => {});
	const hydrate = vi.fn();
	const dropSeededDraft = extras.dropSeededDraft ?? vi.fn();
	const session = createBoardSession({
		scope,
		timeline,
		model,
		formCache,
		recapCache,
		navigateToInstance,
		hydrate,
		dropSeededDraft
	});
	return {
		session,
		model,
		formCache,
		recapCache,
		navigateToInstance,
		hydrate,
		dropSeededDraft,
		formFetch
	};
}

function testModel() {
	return new BoardTimelineModel({
		syncUrl: () => {},
		embedOpen: new BoardEmbedOpen()
	});
}

describe('boardScopeKey', () => {
	test('encodes boot and instance distinctly', () => {
		expect(boardScopeKey({ kind: 'boot', stream: 'pv-recovery' })).toBe('pv-recovery||boot');
		expect(
			boardScopeKey({
				kind: 'instance',
				stream: 'pv-recovery',
				instance: '261102-1'
			})
		).toBe('pv-recovery|261102-1|instance');
	});
});

describe('BoardSession', () => {
	test('load boot uses TimelineLoadQuery { stream } only', async () => {
		const view = bootView();
		const timeline = fakeTimeline(async (q) => {
			expect(q).toEqual({ stream: 'pv-recovery' });
			expect('instance' in q).toBe(false);
			return view;
		});
		const { session, model } = harness({ kind: 'boot', stream: 'pv-recovery' }, timeline);

		await session.load();

		expect(timeline.loads).toEqual([{ stream: 'pv-recovery' }]);
		expect(session.view).toEqual(view);
		expect(session.loading).toBe(false);
		expect(session.error).toBe('');
		expect(session.scopeKey).toBe('pv-recovery||boot');
		expect(model.view).toEqual(view);
	});

	test('load instance uses TimelineLoadQuery { stream, instance }', async () => {
		const view = instanceView();
		const timeline = fakeTimeline(async () => view);
		const { session, hydrate } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline
		);

		await session.load();

		expect(timeline.loads).toEqual([{ stream: 'pv-recovery', instance: '261102-1' }]);
		expect(session.view).toEqual(view);
		expect(hydrate).toHaveBeenCalledWith({
			stream: 'pv-recovery',
			instance: '261102-1'
		});
	});

	test('reload refreshes with the same query and keeps view on failure', async () => {
		const first = instanceView();
		const second = { ...first, label: 'Updated' };
		let n = 0;
		const timeline = fakeTimeline(async () => {
			n += 1;
			if (n === 1) return first;
			if (n === 2) return second;
			throw new Error('boom');
		});
		const { session, formCache } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline
		);

		await session.load();
		const readyAddr = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});
		formCache.putReady(readyAddr, {
			jobId: 'intake',
			taskId: 'register',
			jobInstanceId: '261102-1',
			title: 'Register',
			surface: 'live',
			schema: { type: 'object' },
			uiSchema: {},
			initialData: {},
			chrome: [],
			chromeFieldIds: [],
			sealFieldIds: [],
			bindings: { domain: {} }
		});

		await session.reload();
		expect(session.view?.label).toBe('Updated');
		expect(formCache.get(taskAddressKey(readyAddr))?.status).toBe('ready');

		await session.reload();
		expect(session.view?.label).toBe('Updated');
		expect(timeline.loads).toHaveLength(3);
	});

	test('adoptInstance stages putReady and soft-navigates to instance', async () => {
		const timeline = fakeTimeline(async () => bootView());
		const { session, formCache, navigateToInstance } = harness(
			{ kind: 'boot', stream: 'pv-recovery' },
			timeline
		);
		await session.load();

		const nextAddr = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});
		const bundle: TaskFormBundle = {
			jobId: 'intake',
			taskId: 'register',
			jobInstanceId: '261102-1',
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
		const focus: BoardTaskFocus = {
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		};

		await session.adoptInstance('261102-1', {
			focus,
			bundleAddr: nextAddr,
			bundle
		});

		expect(formCache.get(taskAddressKey(nextAddr))?.status).toBe('ready');
		expect(navigateToInstance).toHaveBeenCalledWith({
			stream: 'pv-recovery',
			instance: '261102-1',
			focus
		});
		expect(session.scope).toEqual({
			kind: 'instance',
			stream: 'pv-recovery',
			instance: '261102-1'
		});
		expect(session.scopeKey).toBe('pv-recovery|261102-1|instance');
	});

	test('load surfaces port errors without a view', async () => {
		const timeline = fakeTimeline(async () => {
			throw new Error('timeline down');
		});
		const { session } = harness({ kind: 'boot', stream: 'pv-recovery' }, timeline);

		await session.load();

		expect(session.view).toBeNull();
		expect(session.loading).toBe(false);
		expect(session.error).toBe('timeline down');
	});

	test('domainChanged stay reloads timeline and hydrates worklist', async () => {
		const first = instanceView();
		const second = { ...first, label: 'After commit' };
		let n = 0;
		const timeline = fakeTimeline(async () => {
			n += 1;
			return n === 1 ? first : second;
		});
		const { session, hydrate } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline
		);
		await session.load();
		hydrate.mockClear();

		const addr = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});
		await session.domainChanged({
			origin: 'own',
			revision: 2,
			addr,
			follow: 'stay',
			submitMany: false
		});

		expect(session.view?.label).toBe('After commit');
		expect(timeline.loads).toHaveLength(2);
		expect(hydrate).toHaveBeenCalledWith({
			stream: 'pv-recovery',
			instance: '261102-1'
		});
	});

	test('domainChanged stay submitMany refetches ready form bundles', async () => {
		const formFetch = vi.fn(async () => ({
			jobId: 'intake',
			taskId: 'register',
			jobInstanceId: '261102-1',
			title: 'Register refreshed',
			surface: 'live' as const,
			schema: { type: 'object' },
			uiSchema: {},
			initialData: {},
			chrome: [],
			chromeFieldIds: [],
			sealFieldIds: [],
			bindings: { domain: { x: 1 } }
		}));
		const timeline = fakeTimeline(async () => instanceView());
		const formCache = createBoardFormCache({ taskForm: { fetch: formFetch } });
		const recapCache = createBoardRecapCache({
			taskRecap: { fetch: vi.fn(async () => []) }
		});
		const model = testModel();
		const session = createBoardSession({
			scope: { kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			model,
			formCache,
			recapCache,
			navigateToInstance: vi.fn(async () => {})
		});
		await session.load();

		const readyAddr = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});
		formCache.putReady(readyAddr, {
			jobId: 'intake',
			taskId: 'register',
			jobInstanceId: '261102-1',
			title: 'Register',
			surface: 'live',
			schema: { type: 'object' },
			uiSchema: {},
			initialData: {},
			chrome: [],
			chromeFieldIds: [],
			sealFieldIds: [],
			bindings: { domain: {} }
		});

		await session.domainChanged({
			origin: 'own',
			revision: 2,
			addr: readyAddr,
			follow: 'stay',
			submitMany: true
		});
		expect(formCache.get(taskAddressKey(readyAddr))?.status).toBe('ready');
		expect(formCache.get(taskAddressKey(readyAddr))?.bundle?.title).toBe('Register refreshed');
		expect(formCache.get(taskAddressKey(readyAddr))?.draftGeneration).toBe(1);
		expect(formFetch).toHaveBeenCalled();
	});

	test('domainChanged stay keeps ready many-recap rows painted until refetch lands', async () => {
		const oldTable = {
			mode: 'submission' as const,
			columns: [{ key: 'n', title: 'N' }],
			rows: [
				{
					key: 'register-1',
					cells: { n: 1 },
					submissionId: '2026-01-01T00:00:00Z',
					timestamp: '2026-01-01T00:00:00Z',
					userId: 'u1',
					userName: 'U1'
				}
			]
		};
		const nextTable = {
			...oldTable,
			rows: [
				...oldTable.rows,
				{
					key: 'register-2',
					cells: { n: 2 },
					submissionId: '2026-01-02T00:00:00Z',
					timestamp: '2026-01-02T00:00:00Z',
					userId: 'u1',
					userName: 'U1'
				}
			]
		};
		let resolveRecap!: (table: typeof nextTable) => void;
		const recapFetch = vi.fn(
			() =>
				new Promise<typeof nextTable>((resolve) => {
					resolveRecap = resolve;
				})
		);
		const timeline = fakeTimeline(async () => instanceView());
		const formCache = createBoardFormCache({
			taskForm: {
				fetch: vi.fn(async () => ({
					jobId: 'intake',
					taskId: 'register',
					jobInstanceId: '261102-1',
					title: 'Register',
					surface: 'live' as const,
					schema: { type: 'object' },
					uiSchema: {},
					initialData: {},
					chrome: [],
					chromeFieldIds: [],
					sealFieldIds: [],
					bindings: { domain: {} }
				}))
			}
		});
		const recapCache = createBoardRecapCache({
			taskRecap: { fetch: recapFetch }
		});
		const model = testModel();
		const session = createBoardSession({
			scope: { kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			model,
			formCache,
			recapCache,
			navigateToInstance: vi.fn(async () => {})
		});
		await session.load();

		const addr = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});
		recapCache.putReady(addr, oldTable);

		const changed = session.domainChanged({
			origin: 'own',
			revision: 2,
			addr,
			follow: 'stay',
			submitMany: true
		});
		await vi.waitFor(() => expect(recapFetch).toHaveBeenCalled());
		// Stay must not wipe the Done-band table while the soft refetch is in flight.
		expect(recapCache.get(taskAddressKey(addr))?.status).toBe('ready');
		expect(recapCache.get(taskAddressKey(addr))?.table).toBe(oldTable);

		resolveRecap(nextTable);
		await changed;
		expect(recapCache.get(taskAddressKey(addr))?.table.rows).toHaveLength(2);
		expect(recapCache.get(taskAddressKey(addr))?.status).toBe('ready');
	});

	test('domainChanged stay without submitMany leaves form bundles ready', async () => {
		const timeline = fakeTimeline(async () => instanceView());
		const { session, formCache } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline
		);
		await session.load();
		const readyAddr = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});
		formCache.putReady(readyAddr, {
			jobId: 'intake',
			taskId: 'register',
			jobInstanceId: '261102-1',
			title: 'Register',
			surface: 'live',
			schema: { type: 'object' },
			uiSchema: {},
			initialData: {},
			chrome: [],
			chromeFieldIds: [],
			sealFieldIds: [],
			bindings: { domain: {} }
		});

		await session.domainChanged({
			origin: 'own',
			revision: 2,
			addr: readyAddr,
			follow: 'stay',
			submitMany: false
		});

		expect(formCache.get(taskAddressKey(readyAddr))?.status).toBe('ready');
		expect(formCache.get(taskAddressKey(readyAddr))?.bundle?.title).toBe('Register');
	});

	test('domainChanged advance invalidates and re-enqueues that recap', async () => {
		const recapTable = (taskId: string, n: number) => ({
			mode: 'submission' as const,
			columns: [{ key: 'n', title: 'N' }],
			rows: [
				{
					key: `${taskId}-${n}`,
					cells: { n },
					submissionId: `2026-01-0${n}T00:00:00Z`,
					timestamp: `2026-01-0${n}T00:00:00Z`,
					userId: 'u1',
					userName: 'U1'
				}
			]
		});
		const recapFetch = vi.fn(async () => recapTable('register', 2));
		const timeline = fakeTimeline(async () => instanceView());
		const formCache = createBoardFormCache({
			taskForm: {
				fetch: vi.fn(async () => {
					throw new Error('unexpected form fetch');
				})
			}
		});
		const recapCache = createBoardRecapCache({
			taskRecap: { fetch: recapFetch }
		});
		const model = testModel();
		const session = createBoardSession({
			scope: { kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			model,
			formCache,
			recapCache,
			navigateToInstance: vi.fn(async () => {})
		});
		await session.load();

		const addr = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});
		recapCache.putReady(addr, recapTable('register', 1));
		expect(recapCache.get(taskAddressKey(addr))?.table.rows[0]?.cells.n).toBe(1);

		await session.domainChanged({
			origin: 'own',
			revision: 2,
			addr,
			follow: 'advance',
			submitMany: false
		});
		expect(recapCache.get(taskAddressKey(addr))?.status).toBe('ready');
		expect(recapCache.get(taskAddressKey(addr))?.table.rows[0]?.cells.n).toBe(2);
		expect(recapFetch).toHaveBeenCalled();
	});

	test('domainChanged leaving refreshes only the recap', async () => {
		const recapTable = (taskId: string, n: number) => ({
			mode: 'submission' as const,
			columns: [{ key: 'n', title: 'N' }],
			rows: [
				{
					key: `${taskId}-${n}`,
					cells: { n },
					submissionId: `2026-01-0${n}T00:00:00Z`,
					timestamp: `2026-01-0${n}T00:00:00Z`,
					userId: 'u1',
					userName: 'U1'
				}
			]
		});
		const recapFetch = vi.fn(async () => recapTable('register', 2));
		const timeline = fakeTimeline(async () => instanceView());
		const formCache = createBoardFormCache({
			taskForm: {
				fetch: vi.fn(async () => {
					throw new Error('unexpected form fetch');
				})
			}
		});
		const recapCache = createBoardRecapCache({
			taskRecap: { fetch: recapFetch }
		});
		const model = testModel();
		const hydrate = vi.fn();
		const session = createBoardSession({
			scope: { kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			model,
			formCache,
			recapCache,
			navigateToInstance: vi.fn(async () => {}),
			hydrate
		});
		await session.load();
		hydrate.mockClear();

		const addr = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});
		recapCache.putReady(addr, recapTable('register', 1));

		await session.domainChanged({
			origin: 'own',
			revision: 2,
			addr,
			follow: 'leaving',
			submitMany: false
		});

		expect(recapCache.get(taskAddressKey(addr))?.status).toBe('ready');
		expect(recapCache.get(taskAddressKey(addr))?.table.rows[0]?.cells.n).toBe(2);
		expect(recapFetch).toHaveBeenCalled();
		expect(timeline.loads).toHaveLength(1);
		expect(hydrate).not.toHaveBeenCalled();
	});

	test('domainChanged own also revalidates other ready recaps in place', async () => {
		const recapTable = (taskId: string, n: number) => ({
			mode: 'entity' as const,
			columns: [{ key: 'n', title: 'N' }],
			rows: [
				{
					key: `${taskId}-row`,
					cells: { n },
					submissionId: `2026-01-0${n}T00:00:00Z`,
					timestamp: `2026-01-0${n}T00:00:00Z`,
					userId: 'u1',
					userName: 'U1'
				}
			]
		});
		const recapFetch = vi.fn(async (req: { taskId: string }) =>
			recapTable(req.taskId, 2)
		);
		const timeline = fakeTimeline(async () => instanceView());
		const formCache = createBoardFormCache({
			taskForm: {
				fetch: vi.fn(async () => {
					throw new Error('unexpected form fetch');
				})
			}
		});
		const recapCache = createBoardRecapCache({
			taskRecap: { fetch: recapFetch }
		});
		const model = testModel();
		const session = createBoardSession({
			scope: { kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			model,
			formCache,
			recapCache,
			navigateToInstance: vi.fn(async () => {})
		});
		await session.load();

		const weigh = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'weigh'
		});
		const register = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});
		recapCache.putReady(weigh, recapTable('weigh', 1));
		recapCache.putReady(register, recapTable('register', 1));
		const oldRegister = recapCache.get(taskAddressKey(register))?.table;

		await session.domainChanged({
			origin: 'own',
			revision: 2,
			addr: weigh,
			follow: 'advance',
			submitMany: false
		});

		expect(recapCache.get(taskAddressKey(weigh))?.table.rows[0]?.cells.n).toBe(2);
		expect(recapCache.get(taskAddressKey(register))?.table.rows[0]?.cells.n).toBe(2);
		expect(recapCache.get(taskAddressKey(register))?.status).toBe('ready');
		expect(recapCache.get(taskAddressKey(register))?.table).not.toBe(oldRegister);
	});

	test('domainChanged advance without a view hydrates on instance scope', async () => {
		const timeline = fakeTimeline(async () => instanceView());
		const { session, hydrate } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline
		);
		const addr = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});

		await session.domainChanged({
			origin: 'own',
			revision: 2,
			addr,
			follow: 'advance',
			submitMany: false
		});

		expect(timeline.loads).toHaveLength(0);
		expect(hydrate).toHaveBeenCalledWith({
			stream: 'pv-recovery',
			instance: '261102-1'
		});
	});

	test('domainChanged advance without a view does nothing on boot scope', async () => {
		const timeline = fakeTimeline(async () => bootView());
		const { session, hydrate } = harness({ kind: 'boot', stream: 'pv-recovery' }, timeline);
		const addr = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});

		await session.domainChanged({
			origin: 'own',
			revision: 2,
			addr,
			follow: 'advance',
			submitMany: false
		});

		expect(timeline.loads).toHaveLength(0);
		expect(hydrate).not.toHaveBeenCalled();
	});

	test('domainChanged foreign on instance revalidates open forms as stale', async () => {
		const staleBundle: TaskFormBundle = {
			jobId: 'intake',
			taskId: 'register',
			jobInstanceId: '261102-1',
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
		const freshBundle: TaskFormBundle = {
			...staleBundle,
			title: 'Register foreign'
		};
		let resolveForm!: (b: TaskFormBundle) => void;
		const formFetch = vi.fn(
			() =>
				new Promise<TaskFormBundle>((resolve) => {
					resolveForm = resolve;
				})
		);
		const first = instanceView();
		const second = { ...first, label: 'After foreign' };
		let n = 0;
		const timeline = fakeTimeline(async () => {
			n += 1;
			return n === 1 ? first : second;
		});
		const addr = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});
		const orgSession = new OrgSession({ hydrate: false, flushOnHide: false, storage: null });
		const draft = draftAddressForTask(addr);
		orgSession.seedDraft(draft.taskPath, draft.draftBagInstanceKey, { client: 'seed' });
		orgSession.setDraft(draft.taskPath, draft.draftBagInstanceKey, { client: 'dirty' });
		const dropSeededDraft = vi.fn((a: typeof addr) => {
			const d = draftAddressForTask(a);
			orgSession.dropSeededDraft(d.taskPath, d.draftBagInstanceKey);
		});
		const { session, model, formCache, hydrate } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			{ formFetch, dropSeededDraft }
		);
		await session.load();
		hydrate.mockClear();

		formCache.putReady(addr, staleBundle);
		model.setBodyOpen(addr, true);

		const changed = session.domainChanged({ origin: 'foreign', revision: 2 });
		await vi.waitFor(() => {
			expect(formFetch).toHaveBeenCalled();
		});
		expect(formCache.get(taskAddressKey(addr))?.status).toBe('ready');
		expect(formCache.get(taskAddressKey(addr))?.bundle).toBe(staleBundle);

		resolveForm(freshBundle);
		await changed;
		expect(formCache.get(taskAddressKey(addr))?.stale).toBe(true);
		expect(formCache.get(taskAddressKey(addr))?.bundle).toBe(staleBundle);
		expect(formCache.get(taskAddressKey(addr))?.draftGeneration).toBe(0);
		expect(session.view?.label).toBe('After foreign');
		expect(hydrate).toHaveBeenCalledWith({
			stream: 'pv-recovery',
			instance: '261102-1',
			background: true
		});

		session.acceptStale(addr);
		expect(dropSeededDraft).toHaveBeenCalledTimes(1);
		expect(dropSeededDraft).toHaveBeenCalledWith(addr);
		expect(formCache.get(taskAddressKey(addr))?.bundle).toBe(freshBundle);
		expect(formCache.get(taskAddressKey(addr))?.stale).toBe(false);
		expect(formCache.get(taskAddressKey(addr))?.draftGeneration).toBe(1);
		expect(orgSession.getDraft(draft.taskPath, draft.draftBagInstanceKey)).toEqual({
			client: 'dirty'
		});
		expect(orgSession.hasDirtyDraft(draft.taskPath, draft.draftBagInstanceKey)).toBe(true);
	});

	test('domainChanged foreign on closed body soft-swaps without stale', async () => {
		const staleBundle: TaskFormBundle = {
			jobId: 'intake',
			taskId: 'register',
			jobInstanceId: '261102-1',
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
		const freshBundle: TaskFormBundle = { ...staleBundle, title: 'Register foreign' };
		const formFetch = vi.fn(async () => freshBundle);
		const first = instanceView('pv-recovery', '261102-1', 1);
		const second = { ...first, label: 'After foreign', revision: 2 };
		let n = 0;
		const timeline = fakeTimeline(async () => {
			n += 1;
			return n === 1 ? first : second;
		});
		const dropSeededDraft = vi.fn();
		const { session, formCache } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			{ formFetch, dropSeededDraft }
		);
		await session.load();

		const addr = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});
		formCache.putReady(addr, staleBundle);

		await session.domainChanged({ origin: 'foreign', revision: 2 });

		expect(formCache.get(taskAddressKey(addr))?.status).toBe('ready');
		expect(formCache.get(taskAddressKey(addr))?.bundle).toBe(freshBundle);
		expect(formCache.get(taskAddressKey(addr))?.stale).not.toBe(true);
		expect(dropSeededDraft).toHaveBeenCalledWith(addr);
	});

	test('domainChanged foreign on boot only reloads the timeline', async () => {
		const first = bootView();
		const second = { ...first, label: 'Boot after foreign' };
		let n = 0;
		const timeline = fakeTimeline(async () => {
			n += 1;
			return n === 1 ? first : second;
		});
		const formFetch = vi.fn(async () => {
			throw new Error('unexpected form fetch');
		});
		const { session, formCache, hydrate } = harness(
			{ kind: 'boot', stream: 'pv-recovery' },
			timeline,
			{ formFetch }
		);
		await session.load();
		hydrate.mockClear();

		const readyAddr = normalizeTaskAddress({
			stream: 'pv-recovery',
			instance: '',
			jobId: 'intake',
			jobInstanceId: '',
			taskId: 'truckArrive'
		});
		formCache.putReady(readyAddr, {
			jobId: 'intake',
			taskId: 'truckArrive',
			jobInstanceId: '',
			title: 'Truck',
			surface: 'live',
			schema: { type: 'object' },
			uiSchema: {},
			initialData: {},
			chrome: [],
			chromeFieldIds: [],
			sealFieldIds: [],
			bindings: { domain: {} }
		});

		await session.domainChanged({ origin: 'foreign', revision: 2 });

		expect(session.view?.label).toBe('Boot after foreign');
		expect(timeline.loads).toHaveLength(2);
		expect(hydrate).not.toHaveBeenCalled();
		expect(formFetch).not.toHaveBeenCalled();
		expect(formCache.get(taskAddressKey(readyAddr))?.status).toBe('ready');
		expect(formCache.get(taskAddressKey(readyAddr))?.bundle?.title).toBe('Truck');
	});

	function connectHarness(views: TimelineView[]) {
		let n = 0;
		const timeline = fakeTimeline(async () => {
			const next = views[Math.min(n, views.length - 1)]!;
			n += 1;
			return next;
		});
		let onRevision: ((revision: number) => void) | undefined;
		let unsubscribedEvents = false;
		const events: DomainEventsPort = {
			subscribe(_stream, handler) {
				onRevision = handler;
				return () => {
					unsubscribedEvents = true;
					onRevision = undefined;
				};
			}
		};
		let observer: CommitObserver | undefined;
		let unsubscribedCommits = false;
		const commits = {
			observeCommits(obs: CommitObserver) {
				observer = obs;
				return () => {
					unsubscribedCommits = true;
					observer = undefined;
				};
			}
		};
		const formCache = createBoardFormCache({
			taskForm: {
				fetch: vi.fn(async () => {
					throw new Error('unexpected form fetch');
				})
			}
		});
		const recapCache = createBoardRecapCache({
			taskRecap: {
				fetch: vi.fn(async () => ({
					mode: 'submission' as const,
					columns: [],
					rows: []
				}))
			}
		});
		const model = testModel();
		const session = createBoardSession({
			scope: { kind: 'instance', stream: 'recycling', instance: '261102-1' },
			timeline,
			model,
			formCache,
			recapCache,
			navigateToInstance: vi.fn(async () => {}),
			events,
			commits
		});
		return {
			session,
			timeline,
			formCache,
			model,
			get onRevision() {
				return onRevision;
			},
			get observer() {
				return observer;
			},
			get unsubscribedEvents() {
				return unsubscribedEvents;
			},
			get unsubscribedCommits() {
				return unsubscribedCommits;
			}
		};
	}

	test('connect: echo of loaded revision is ignored; next revision refreshes once', async () => {
		const first = instanceView('recycling', '261102-1', 1);
		const second = { ...first, label: 'After foreign', revision: 2 };
		const h = connectHarness([first, second]);
		await h.session.load();
		h.session.connect();

		h.onRevision!(1);
		await new Promise((r) => setTimeout(r, 0));
		expect(h.timeline.loads).toHaveLength(1);

		h.onRevision!(2);
		await vi.waitFor(() => {
			expect(h.timeline.loads).toHaveLength(2);
		});
		expect(h.session.view?.label).toBe('After foreign');
	});

	test('connect: own Commit echo during flight causes no refresh', async () => {
		const first = instanceView('recycling', '261102-1', 1);
		const h = connectHarness([first]);
		await h.session.load();
		h.session.connect();

		h.observer!.started();
		h.onRevision!(2);
		h.observer!.settled(2);
		await new Promise((r) => setTimeout(r, 0));
		expect(h.timeline.loads).toHaveLength(1);
	});

	test('connect: ownCommitMoved plus SSE echo reloads timeline once', async () => {
		const first = instanceView('recycling', '261102-1', 1);
		const second = { ...first, label: 'After own', revision: 2 };
		const h = connectHarness([first, second]);
		await h.session.load();
		h.session.connect();

		const addr = normalizeTaskAddress({
			stream: 'recycling',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});
		const moved = h.session.ownCommitMoved({
			addr,
			follow: 'stay',
			submitMany: false,
			revision: 2
		});
		h.onRevision!(2);
		await moved;

		expect(h.timeline.loads).toHaveLength(2);
		expect(h.session.view?.label).toBe('After own');
	});

	test('connect: SSE echo after own reload/reset stays one reload', async () => {
		const first = instanceView('recycling', '261102-1', 1);
		const second = { ...first, label: 'After own', revision: 2 };
		const h = connectHarness([first, second]);
		await h.session.load();
		h.session.connect();

		const addr = normalizeTaskAddress({
			stream: 'recycling',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});
		await h.session.ownCommitMoved({
			addr,
			follow: 'stay',
			submitMany: false,
			revision: 2
		});
		expect(h.timeline.loads).toHaveLength(2);
		expect(h.session.view?.revision).toBe(2);

		// Echo after successful reload/reset must not turn into a foreign refresh.
		h.onRevision!(2);
		await new Promise((r) => setTimeout(r, 0));
		expect(h.timeline.loads).toHaveLength(2);
		expect(h.session.view?.label).toBe('After own');
	});

	test('setScope + load with lower revision re-baselines so remote tips foreign-refresh', async () => {
		// BoardSession is reused across streams; load must absolute-reset known so a
		// lower revision on the new stream is not stuck behind the prior watermark.
		const high = instanceView('recycling', '261102-1', 5);
		const other = instanceView('recycling', '261102-2', 1);
		const refreshed = { ...other, label: 'After foreign', revision: 2 };
		let n = 0;
		const timeline = fakeTimeline(async () => {
			n += 1;
			if (n === 1) return high;
			if (n === 2) return other;
			return refreshed;
		});
		let onRevision: ((revision: number) => void) | undefined;
		const events: DomainEventsPort = {
			subscribe(_stream, handler) {
				onRevision = handler;
				return () => {
					onRevision = undefined;
				};
			}
		};
		const formCache = createBoardFormCache({
			taskForm: {
				fetch: vi.fn(async () => {
					throw new Error('unexpected form fetch');
				})
			}
		});
		const recapCache = createBoardRecapCache({
			taskRecap: {
				fetch: vi.fn(async () => ({
					mode: 'submission' as const,
					columns: [],
					rows: []
				}))
			}
		});
		const model = testModel();
		const session = createBoardSession({
			scope: { kind: 'instance', stream: 'recycling', instance: '261102-1' },
			timeline,
			model,
			formCache,
			recapCache,
			events,
			commits: { observeCommits: () => () => {} },
			navigateToInstance: vi.fn(async () => {}),
			hydrate: vi.fn()
		});

		await session.load();
		expect(session.view?.revision).toBe(5);
		session.connect();

		session.setScope({ kind: 'instance', stream: 'recycling', instance: '261102-2' });
		await session.load();
		expect(session.view?.revision).toBe(1);
		expect(timeline.loads).toHaveLength(2);

		onRevision!(2);
		await vi.waitFor(() => {
			expect(timeline.loads).toHaveLength(3);
		});
		expect(session.view?.label).toBe('After foreign');
		expect(session.view?.revision).toBe(2);
	});

	test('own stay submitMany: lagging timeline reset must not make SSE echo mark form stale', async () => {
		// Pesa bancale path: stay+many remount, body still open (done-band / reopen Add).
		// If reload paints an older revision than noteOwn, reset must not rewind known
		// or the Commit's own SSE becomes "another operator" stale.
		const first = instanceView('recycling', '261102-1', 1);
		const lagging = { ...first, label: 'Lagging', revision: 1 };
		const remountBundle: TaskFormBundle = {
			stream: 'recycling',
			jobId: 'intake',
			taskId: 'register',
			title: 'Pesa remount',
			schema: { type: 'object', properties: {} },
			uiSchema: {},
			bindings: {},
			catalogs: {},
			links: { self: '/forms/intake/register' }
		};
		const formFetch = vi.fn(async () => remountBundle);
		let n = 0;
		const timeline = fakeTimeline(async () => {
			const views = [first, lagging];
			const next = views[Math.min(n, views.length - 1)]!;
			n += 1;
			return next;
		});
		let onRevision: ((revision: number) => void) | undefined;
		const events: DomainEventsPort = {
			subscribe(_stream, handler) {
				onRevision = handler;
				return () => {
					onRevision = undefined;
				};
			}
		};
		const formCache = createBoardFormCache({ taskForm: { fetch: formFetch } });
		const recapCache = createBoardRecapCache({
			taskRecap: {
				fetch: vi.fn(async () => ({
					mode: 'submission' as const,
					columns: [],
					rows: []
				}))
			}
		});
		const model = testModel();
		const session = createBoardSession({
			scope: { kind: 'instance', stream: 'recycling', instance: '261102-1' },
			timeline,
			model,
			formCache,
			recapCache,
			events,
			commits: { observeCommits: () => () => {} },
			navigateToInstance: vi.fn(async () => {}),
			hydrate: vi.fn(),
			dropSeededDraft: vi.fn()
		});
		const addr = normalizeTaskAddress({
			stream: 'recycling',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});
		await session.load();
		session.connect();
		formCache.putReady(addr, { ...remountBundle, title: 'Before' });
		model.setBodyOpen(addr, true);

		const moved = session.ownCommitMoved({
			addr,
			follow: 'stay',
			submitMany: true,
			revision: 2
		});
		await moved;
		expect(formCache.get(taskAddressKey(addr))?.status).toBe('ready');
		expect(formCache.get(taskAddressKey(addr))?.stale).not.toBe(true);

		onRevision!(2);
		await vi.waitFor(() => {
			expect(timeline.loads.length).toBeGreaterThanOrEqual(2);
		});
		await new Promise((r) => setTimeout(r, 0));

		expect(formCache.get(taskAddressKey(addr))?.stale).not.toBe(true);
	});

	test('connect: foreign write during own Commit refreshes once after settle', async () => {
		const first = instanceView('recycling', '261102-1', 1);
		const second = { ...first, label: 'After gap', revision: 3 };
		const h = connectHarness([first, second]);
		await h.session.load();
		h.session.connect();

		h.observer!.started();
		h.onRevision!(2);
		h.onRevision!(3);
		h.observer!.settled(3);
		await vi.waitFor(() => {
			expect(h.timeline.loads).toHaveLength(2);
		});
		expect(h.session.view?.label).toBe('After gap');
	});

	test('connect dispose unsubscribes events and commits', async () => {
		const first = instanceView('recycling', '261102-1', 1);
		const h = connectHarness([first]);
		await h.session.load();
		const dispose = h.session.connect();
		dispose();
		expect(h.unsubscribedEvents).toBe(true);
		expect(h.unsubscribedCommits).toBe(true);
	});

	test('failed reload re-arms so the same tip can foreign-refresh again', async () => {
		const first = instanceView('recycling', '261102-1', 1);
		const ok = { ...first, label: 'Recovered', revision: 2 };
		let n = 0;
		const timeline = fakeTimeline(async () => {
			n += 1;
			if (n === 1) return first;
			if (n === 2) throw new Error('reload failed');
			return ok;
		});
		let onRevision: ((revision: number) => void) | undefined;
		const events: DomainEventsPort = {
			subscribe(_stream, handler) {
				onRevision = handler;
				return () => {};
			}
		};
		const formCache = createBoardFormCache({
			taskForm: {
				fetch: vi.fn(async () => {
					throw new Error('unexpected form fetch');
				})
			}
		});
		const recapCache = createBoardRecapCache({
			taskRecap: {
				fetch: vi.fn(async () => ({
					mode: 'submission' as const,
					columns: [],
					rows: []
				}))
			}
		});
		const model = testModel();
		const session = createBoardSession({
			scope: { kind: 'instance', stream: 'recycling', instance: '261102-1' },
			timeline,
			model,
			formCache,
			recapCache,
			navigateToInstance: vi.fn(async () => {}),
			events,
			commits: {
				observeCommits() {
					return () => {};
				}
			}
		});
		await session.load();
		session.connect();

		onRevision!(2);
		await vi.waitFor(() => {
			expect(timeline.loads).toHaveLength(2);
		});
		expect(session.view?.revision).toBe(1);
		expect(session.view?.label).toBe(first.label);

		onRevision!(2);
		await vi.waitFor(() => {
			expect(timeline.loads).toHaveLength(3);
		});
		expect(session.view?.label).toBe('Recovered');
		expect(session.view?.revision).toBe(2);
	});

	test('own and foreign domainChanged in the same tick run as one batch', async () => {
		const first = instanceView('recycling', '261102-1', 1);
		const second = { ...first, label: 'Batched', revision: 3 };
		let n = 0;
		const timeline = fakeTimeline(async () => {
			n += 1;
			return n === 1 ? first : second;
		});

		const staleBundle: TaskFormBundle = {
			jobId: 'intake',
			taskId: 'register',
			jobInstanceId: '261102-1',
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
		const freshBundle: TaskFormBundle = { ...staleBundle, title: 'Register next' };
		const formFetch = vi.fn(async () => freshBundle);

		const formCache = createBoardFormCache({ taskForm: { fetch: formFetch } });
		const recapCache = createBoardRecapCache({
			taskRecap: {
				fetch: vi.fn(async () => ({
					mode: 'submission' as const,
					columns: [],
					rows: []
				}))
			}
		});
		const model = testModel();
		const session = createBoardSession({
			scope: { kind: 'instance', stream: 'recycling', instance: '261102-1' },
			timeline,
			model,
			formCache,
			recapCache,
			navigateToInstance: vi.fn(async () => {})
		});

		await session.load();

		const addr = normalizeTaskAddress({
			stream: 'recycling',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});
		formCache.putReady(addr, staleBundle);
		model.setBodyOpen(addr, true);

		const own = session.ownCommitMoved({
			addr,
			follow: 'stay',
			submitMany: false,
			revision: 2
		});
		const foreign = session.domainChanged({ origin: 'foreign', revision: 3 });
		await Promise.all([own, foreign]);

		expect(timeline.loads).toHaveLength(2);
		expect(session.view?.label).toBe('Batched');
		expect(formCache.get(taskAddressKey(addr))?.stale).not.toBe(true);
		expect(formCache.get(taskAddressKey(addr))?.bundle).toBe(freshBundle);
	});

	test('same-tick own stay submitMany plus foreign remounts (loading→ready, not stale)', async () => {
		const first = instanceView('recycling', '261102-1', 1);
		const second = { ...first, label: 'Remount batch', revision: 3 };
		let n = 0;
		const timeline = fakeTimeline(async () => {
			n += 1;
			return n === 1 ? first : second;
		});

		const readyBundle: TaskFormBundle = {
			jobId: 'intake',
			taskId: 'register',
			jobInstanceId: '261102-1',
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
		const remounted: TaskFormBundle = { ...readyBundle, title: 'Register remounted' };
		let resolveForm!: (b: TaskFormBundle) => void;
		const formFetch = vi.fn(
			() =>
				new Promise<TaskFormBundle>((resolve) => {
					resolveForm = resolve;
				})
		);

		const formCache = createBoardFormCache({ taskForm: { fetch: formFetch } });
		const recapCache = createBoardRecapCache({
			taskRecap: {
				fetch: vi.fn(async () => ({
					mode: 'submission' as const,
					columns: [],
					rows: []
				}))
			}
		});
		const model = testModel();
		const session = createBoardSession({
			scope: { kind: 'instance', stream: 'recycling', instance: '261102-1' },
			timeline,
			model,
			formCache,
			recapCache,
			navigateToInstance: vi.fn(async () => {})
		});

		await session.load();

		const addr = normalizeTaskAddress({
			stream: 'recycling',
			instance: '261102-1',
			jobId: 'intake',
			jobInstanceId: '261102-1',
			taskId: 'register'
		});
		formCache.putReady(addr, readyBundle);
		model.setBodyOpen(addr, true);

		const own = session.ownCommitMoved({
			addr,
			follow: 'stay',
			submitMany: true,
			revision: 2
		});
		const foreign = session.domainChanged({ origin: 'foreign', revision: 3 });

		await vi.waitFor(() => {
			expect(formCache.get(taskAddressKey(addr))?.status).toBe('loading');
		});
		expect(formCache.get(taskAddressKey(addr))?.stale).not.toBe(true);

		resolveForm(remounted);
		await Promise.all([own, foreign]);

		expect(timeline.loads).toHaveLength(2);
		expect(session.view?.label).toBe('Remount batch');
		expect(formCache.get(taskAddressKey(addr))?.status).toBe('ready');
		expect(formCache.get(taskAddressKey(addr))?.bundle?.title).toBe('Register remounted');
		expect(formCache.get(taskAddressKey(addr))?.stale).not.toBe(true);
		expect(formCache.get(taskAddressKey(addr))?.draftGeneration).toBe(1);
	});

	test('newer timeline apply wins; stale completion does not rewind view or known', async () => {
		const first = instanceView('recycling', '261102-1', 1);
		const older = { ...first, label: 'Older reload', revision: 2 };
		const newer = { ...first, label: 'Newer reload', revision: 3 };
		let n = 0;
		const pending: Array<(view: TimelineView) => void> = [];
		const timeline = fakeTimeline(async () => {
			n += 1;
			if (n === 1) return first;
			return new Promise<TimelineView>((resolve) => {
				pending.push(resolve);
			});
		});

		let onRevision: ((revision: number) => void) | undefined;
		const events: DomainEventsPort = {
			subscribe(_stream, handler) {
				onRevision = handler;
				return () => {};
			}
		};
		const formCache = createBoardFormCache({
			taskForm: {
				fetch: vi.fn(async () => {
					throw new Error('unexpected form fetch');
				})
			}
		});
		const recapCache = createBoardRecapCache({
			taskRecap: {
				fetch: vi.fn(async () => ({
					mode: 'submission' as const,
					columns: [],
					rows: []
				}))
			}
		});
		const model = testModel();
		const session = createBoardSession({
			scope: { kind: 'instance', stream: 'recycling', instance: '261102-1' },
			timeline,
			model,
			formCache,
			recapCache,
			navigateToInstance: vi.fn(async () => {}),
			events,
			commits: {
				observeCommits() {
					return () => {};
				}
			}
		});

		await session.load();
		session.connect();

		const foreign = session.domainChanged({ origin: 'foreign', revision: 2 });
		await vi.waitFor(() => expect(pending).toHaveLength(1));

		const reloaded = session.reload();
		await vi.waitFor(() => expect(pending).toHaveLength(2));

		// Older gen finishes after newer has started — must not paint or reset known backward.
		pending[0]!(older);
		pending[1]!(newer);
		await Promise.all([foreign, reloaded]);

		expect(session.view?.label).toBe('Newer reload');
		expect(session.view?.revision).toBe(3);

		const loadsAfter = timeline.loads.length;
		onRevision!(3);
		await new Promise((r) => setTimeout(r, 0));
		expect(timeline.loads).toHaveLength(loadsAfter);
		expect(session.view?.label).toBe('Newer reload');
	});
});

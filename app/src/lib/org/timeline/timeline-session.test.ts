import { describe, expect, test, vi, type Mock } from 'vitest';

import { CommitDomainError } from '../commit-port.js';
import type { DomainEventsPort } from '../domain-events-port.js';
import type { TaskFormBundle } from '../form/task-form-bundle.js';
import { OrgSession, type CommitObserver } from '../session.svelte.js';
import { normalizeTaskAddress, taskAddressKey, type TaskAddress } from '../task-address.js';
import type { TaskFormPort } from '../task-form-port.js';
import type { TaskRecapPort } from '../task-recap-port.js';
import type { TimelineLoadQuery, TimelinePort } from './timeline-port.js';
import type { TimelineSubstep, TimelineView } from './types.js';
import { TimelineEmbedOpen } from './timeline-embed-open.svelte.js';
import { createTimelineFormCache, formEntryKey, isHeldForm } from './timeline-form-cache.svelte.js';
import { createTimelineRecapCache } from './timeline-recap-cache.svelte.js';
import {
	timelineRouteKey,
	createTimelineSession,
	timelineQueryForRoute,
	type TimelineRoute,
	type NavigateToInstance,
	type TimelineDrafts
} from './timeline-session.svelte.js';
import { timelineCards } from './timeline-held-cards.js';
import { formRefsFromTimeline, TimelineModel } from './timeline-model.svelte.js';
import type { TimelineTaskFocus } from './timeline-url.js';

type HydrateFn = (args: { stream: string; instance: string; background?: boolean }) => void;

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
						status: 'todo',
						orgActionable: true,
						formServed: true,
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
						status: 'todo',
						orgActionable: true,
						formServed: true,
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

function sequencedTimeline(views: TimelineView[]) {
	let n = 0;
	return fakeTimeline(async () => {
		const next = views[Math.min(n, views.length - 1)]!;
		n += 1;
		return next;
	});
}

function registerAddr(
	overrides: Partial<{
		stream: string;
		instance: string;
		jobId: string;
		jobInstanceId: string;
		taskId: string;
	}> = {}
) {
	const stream = overrides.stream ?? 'pv-recovery';
	const instance = overrides.instance ?? '261102-1';
	return normalizeTaskAddress({
		stream,
		instance,
		jobId: overrides.jobId ?? 'intake',
		jobInstanceId: overrides.jobInstanceId ?? instance,
		taskId: overrides.taskId ?? 'register'
	});
}

function formBundle(overrides: Partial<TaskFormBundle> = {}): TaskFormBundle {
	return {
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
		bindings: { domain: {} },
		...overrides
	};
}

function emptyRecapFetch() {
	return vi.fn(async () => ({
		mode: 'submission' as const,
		columns: [],
		rows: [],
		total: 0,
		offset: 0,
		limit: 7
	}));
}

function fakeDomainEventsPort() {
	let onRevision: ((revision: number) => void) | undefined;
	let unsubscribed = false;
	const port: DomainEventsPort = {
		subscribe(_stream, handler) {
			onRevision = handler;
			return () => {
				unsubscribed = true;
				onRevision = undefined;
			};
		}
	};
	return {
		port,
		get onRevision() {
			return onRevision;
		},
		get unsubscribed() {
			return unsubscribed;
		}
	};
}

function fakeCommitsPort() {
	let observer: CommitObserver | undefined;
	let unsubscribed = false;
	const port = {
		observeCommits(obs: CommitObserver) {
			observer = obs;
			return () => {
				unsubscribed = true;
				observer = undefined;
			};
		}
	};
	return {
		port,
		get observer() {
			return observer;
		},
		get unsubscribed() {
			return unsubscribed;
		}
	};
}

function noopCommits() {
	return { observeCommits: () => () => {} };
}

function sessionDrafts(orgSession: OrgSession): TimelineDrafts {
	const bag = (addr: TaskAddress, seed: Record<string, string>) => {
		const d = orgSession.draftAddress(addr, seed);
		return [d.taskPath, d.draftBagInstanceKey] as const;
	};
	return {
		edited: (addr, seed) => orgSession.hasDirtyDraft(...bag(addr, seed)),
		dropPrefill: (addr, seed) => orgSession.dropSeededDraft(...bag(addr, seed)),
		discard: (addr, seed) => orgSession.clearDraft(...bag(addr, seed)),
		forgetRefusal: (addr, seed) => orgSession.clearCommitRefusal(...bag(addr, seed)),
		showPage: orgSession.showPage
	};
}

function harness(
	route: TimelineRoute,
	timeline: TimelinePort,
	extras: {
		formFetch?: Mock<TaskFormPort['fetch']> | TaskFormPort['fetch'];
		recapFetch?: Mock<TaskRecapPort['fetch']> | TaskRecapPort['fetch'];
		drafts?: Partial<TimelineDrafts>;
		events?: DomainEventsPort;
		commits?: { observeCommits(observer: CommitObserver): () => void };
		hydrate?: Mock<HydrateFn> | HydrateFn;
		navigateToInstance?: Mock<NavigateToInstance> | NavigateToInstance;
	} = {}
) {
	const formFetch: Mock<TaskFormPort['fetch']> =
		(extras.formFetch as Mock<TaskFormPort['fetch']> | undefined) ??
		vi.fn(async () => {
			throw new Error('unexpected form fetch');
		});
	const recapFetch: Mock<TaskRecapPort['fetch']> =
		(extras.recapFetch as Mock<TaskRecapPort['fetch']> | undefined) ?? emptyRecapFetch();
	const formCache = createTimelineFormCache({
		taskForm: { fetch: formFetch, peekNumbering: async () => undefined }
	});
	const recapCache = createTimelineRecapCache({
		taskRecap: { fetch: recapFetch }
	});
	const model = new TimelineModel({
		syncUrl: () => {},
		embedOpen: new TimelineEmbedOpen()
	});
	const navigateToInstance: Mock<NavigateToInstance> =
		(extras.navigateToInstance as Mock<NavigateToInstance> | undefined) ?? vi.fn(async () => {});
	const hydrate: Mock<HydrateFn> = (extras.hydrate as Mock<HydrateFn> | undefined) ?? vi.fn();
	const drafts: TimelineDrafts = {
		edited: () => false,
		dropPrefill: () => {},
		discard: () => {},
		forgetRefusal: () => {},
		showPage: () => {},
		...extras.drafts
	};
	const session = createTimelineSession({
		route,
		timeline,
		model,
		formCache,
		recapCache,
		navigateToInstance,
		hydrate,
		drafts,
		events: extras.events,
		commits: extras.commits
	});
	return {
		session,
		model,
		formCache,
		recapCache,
		navigateToInstance,
		hydrate,
		formFetch,
		recapFetch
	};
}

function connectHarness(views: TimelineView[]) {
	const timeline = sequencedTimeline(views);
	const events = fakeDomainEventsPort();
	const commits = fakeCommitsPort();
	const h = harness({ kind: 'instance', stream: 'recycling', instance: '261102-1' }, timeline, {
		events: events.port,
		commits: commits.port
	});
	return {
		...h,
		timeline,
		get onRevision() {
			return events.onRevision;
		},
		get observer() {
			return commits.observer;
		},
		get unsubscribedEvents() {
			return events.unsubscribed;
		},
		get unsubscribedCommits() {
			return commits.unsubscribed;
		}
	};
}

describe('timelineRouteKey', () => {
	test('encodes boot and instance distinctly', () => {
		expect(timelineRouteKey({ kind: 'boot', stream: 'pv-recovery' })).toBe('pv-recovery||boot');
		expect(
			timelineRouteKey({
				kind: 'instance',
				stream: 'pv-recovery',
				instance: '261102-1'
			})
		).toBe('pv-recovery|261102-1|instance');
	});

	test('preview route is distinct from Play boot', () => {
		expect(timelineRouteKey({ kind: 'preview', stream: 'pv-recovery' })).toBe(
			'pv-recovery||preview'
		);
		expect(timelineRouteKey({ kind: 'boot', stream: 'pv-recovery' })).not.toBe(
			timelineRouteKey({ kind: 'preview', stream: 'pv-recovery' })
		);
	});
});

describe('timelineQueryForRoute', () => {
	test('preview route requests preview=1', () => {
		expect(timelineQueryForRoute({ kind: 'preview', stream: 'pv-recovery' })).toEqual({
			stream: 'pv-recovery',
			preview: true
		});
		expect(timelineQueryForRoute({ kind: 'boot', stream: 'pv-recovery' })).toEqual({
			stream: 'pv-recovery'
		});
	});
});

describe('TimelineSession', () => {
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
		expect(session.routeKey).toBe('pv-recovery||boot');
		expect(model.view).toEqual(view);
	});

	test('load preview uses TimelineLoadQuery { stream, preview: true } and stamps form cache', async () => {
		const view = bootView();
		const formFetch = vi.fn(async (req) => {
			expect(req.preview).toBe(true);
			return formBundle({
				jobId: req.jobId,
				taskId: req.taskId,
				jobInstanceId: req.jobInstanceId ?? ''
			});
		});
		const timeline = fakeTimeline(async (q) => {
			expect(q).toEqual({ stream: 'pv-recovery', preview: true });
			return view;
		});
		const { session, formCache } = harness({ kind: 'preview', stream: 'pv-recovery' }, timeline, {
			formFetch
		});

		await session.load();

		expect(timeline.loads).toEqual([{ stream: 'pv-recovery', preview: true }]);
		expect(session.routeKey).toBe('pv-recovery||preview');
		formCache.enqueue([
			normalizeTaskAddress({
				stream: 'pv-recovery',
				instance: '',
				jobId: 'intake',
				jobInstanceId: '',
				taskId: 'register'
			})
		]);
		await vi.waitFor(() => expect(formFetch).toHaveBeenCalled());
		expect(formFetch.mock.calls[0]?.[0]?.preview).toBe(true);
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
		const readyAddr = registerAddr();
		formCache.putReady(readyAddr, formBundle());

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

		const nextAddr = registerAddr();
		const bundle = formBundle();
		const focus: TimelineTaskFocus = {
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
		expect(session.route).toEqual({
			kind: 'instance',
			stream: 'pv-recovery',
			instance: '261102-1'
		});
		expect(session.routeKey).toBe('pv-recovery|261102-1|instance');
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

		const addr = registerAddr();
		await session.domainChanged({
			origin: 'own',
			revision: 2,
			addr,
			follow: 'stay'
		});

		expect(session.view?.label).toBe('After commit');
		expect(timeline.loads).toHaveLength(2);
		expect(hydrate).toHaveBeenCalledWith({
			stream: 'pv-recovery',
			instance: '261102-1'
		});
	});

	test('domainChanged stay soft-refetches ready form bundles without skeleton', async () => {
		const prior = formBundle();
		const refreshed = formBundle({ title: 'Register refreshed', bindings: { domain: { x: 1 } } });
		let resolveForm!: (b: typeof refreshed) => void;
		const formFetch = vi.fn(
			() =>
				new Promise<typeof refreshed>((resolve) => {
					resolveForm = resolve;
				})
		);
		const timeline = fakeTimeline(async () => instanceView());
		const { session, formCache } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			{ formFetch }
		);
		await session.load();

		const readyAddr = registerAddr();
		formCache.putReady(readyAddr, prior);

		const changed = session.domainChanged({
			origin: 'own',
			revision: 2,
			addr: readyAddr,
			follow: 'stay'
		});
		await vi.waitFor(() => expect(formFetch).toHaveBeenCalled());
		expect(formCache.get(taskAddressKey(readyAddr))?.status).toBe('ready');
		expect(formCache.get(taskAddressKey(readyAddr))?.bundle).toBe(prior);
		expect(formCache.get(taskAddressKey(readyAddr))?.draftGeneration).toBe(0);

		resolveForm(refreshed);
		await changed;
		expect(formCache.get(taskAddressKey(readyAddr))?.status).toBe('ready');
		expect(formCache.get(taskAddressKey(readyAddr))?.bundle?.title).toBe('Register refreshed');
		expect(formCache.get(taskAddressKey(readyAddr))?.draftGeneration).toBe(1);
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
			],
			total: 1,
			offset: 0,
			limit: 7
		};
		const nextTable = {
			...oldTable,
			total: 2,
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
		const { session, recapCache } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			{ formFetch: vi.fn(async () => formBundle()), recapFetch }
		);
		await session.load();

		const addr = registerAddr();
		recapCache.putReady(addr, oldTable);

		const changed = session.domainChanged({
			origin: 'own',
			revision: 2,
			addr,
			follow: 'stay'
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

	test('domainChanged stay hard-restarts ready-empty many-recap until fetch lands', async () => {
		// Timeline preload of submitMany N=0 seeds ready-empty; first stay Commit
		// must invalidate+enqueue (loading) instead of soft revalidateAll only.
		const emptyTable = {
			mode: 'submission' as const,
			columns: [{ key: 'n', title: 'N' }],
			rows: [] as Array<{
				key: string;
				cells: Record<string, unknown>;
				submissionId: string;
				timestamp: string;
				userId: string;
				userName: string;
			}>,
			total: 0,
			offset: 0,
			limit: 7
		};
		const nextTable = {
			...emptyTable,
			total: 1,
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
		let resolveRecap!: (table: typeof nextTable) => void;
		const recapFetch = vi.fn(
			() =>
				new Promise<typeof nextTable>((resolve) => {
					resolveRecap = resolve;
				})
		);
		const timeline = fakeTimeline(async () => instanceView());
		const { session, recapCache } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			{ formFetch: vi.fn(async () => formBundle()), recapFetch }
		);
		await session.load();

		const addr = registerAddr();
		recapCache.putReady(addr, emptyTable);
		expect(recapCache.get(taskAddressKey(addr))?.status).toBe('ready');
		expect(recapCache.get(taskAddressKey(addr))?.table.rows).toHaveLength(0);

		const changed = session.domainChanged({
			origin: 'own',
			revision: 2,
			addr,
			follow: 'stay'
		});
		await vi.waitFor(() => expect(recapFetch).toHaveBeenCalled());
		expect(recapCache.get(taskAddressKey(addr))?.status).toBe('loading');

		resolveRecap(nextTable);
		await changed;
		expect(recapCache.get(taskAddressKey(addr))?.status).toBe('ready');
		expect(recapCache.get(taskAddressKey(addr))?.table.rows).toHaveLength(1);
	});

	test('domainChanged stay soft-refreshes a ready Recap whose Scope tab is empty', async () => {
		const scoped = {
			mode: 'entity' as const,
			scope: {
				field: 'material',
				active: 'glass',
				options: [
					{ key: 'glass', label: 'Glass', count: 0 },
					{ key: 'paper', label: 'Paper', count: 2 }
				]
			},
			columns: [{ key: 'n', title: 'N' }],
			rows: [],
			total: 0,
			offset: 0,
			limit: 7
		};
		const refreshed = {
			...scoped,
			scope: {
				...scoped.scope,
				options: [
					{ key: 'glass', label: 'Glass', count: 0 },
					{ key: 'paper', label: 'Paper', count: 3 }
				]
			}
		};
		let resolveRecap!: (table: typeof refreshed) => void;
		const recapFetch = vi.fn(
			() =>
				new Promise<typeof refreshed>((resolve) => {
					resolveRecap = resolve;
				})
		);
		const timeline = fakeTimeline(async () => instanceView());
		const { session, recapCache } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			{ formFetch: vi.fn(async () => formBundle()), recapFetch }
		);
		await session.load();

		const addr = registerAddr();
		recapCache.putReady(addr, scoped);
		const invalidate = vi.spyOn(recapCache, 'invalidate');

		const changed = session.domainChanged({
			origin: 'own',
			revision: 2,
			addr,
			follow: 'stay'
		});
		await vi.waitFor(() => expect(recapFetch).toHaveBeenCalled());
		expect(invalidate).not.toHaveBeenCalled();
		expect(recapCache.get(taskAddressKey(addr))?.status).toBe('ready');

		resolveRecap(refreshed);
		await changed;
		expect(recapCache.get(taskAddressKey(addr))?.table.scope?.options[1].count).toBe(3);
	});

	test('domainChanged stay keeps form bundles ready when their refetch fails', async () => {
		const timeline = fakeTimeline(async () => instanceView());
		const { session, formCache } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline
		);
		await session.load();
		const readyAddr = registerAddr();
		formCache.putReady(readyAddr, formBundle());

		await session.domainChanged({
			origin: 'own',
			revision: 2,
			addr: readyAddr,
			follow: 'stay'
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
			],
			total: 1,
			offset: 0,
			limit: 7
		});
		const recapFetch = vi.fn(async () => recapTable('register', 2));
		const timeline = fakeTimeline(async () => instanceView());
		const { session, recapCache } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			{ recapFetch }
		);
		await session.load();

		const addr = registerAddr();
		recapCache.putReady(addr, recapTable('register', 1));
		expect(recapCache.get(taskAddressKey(addr))?.table.rows[0]?.cells.n).toBe(1);

		await session.domainChanged({
			origin: 'own',
			revision: 2,
			addr,
			follow: 'advance'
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
			],
			total: 1,
			offset: 0,
			limit: 7
		});
		const recapFetch = vi.fn(async () => recapTable('register', 2));
		const timeline = fakeTimeline(async () => instanceView());
		const { session, recapCache, hydrate } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			{ recapFetch }
		);
		await session.load();
		hydrate.mockClear();

		const addr = registerAddr();
		recapCache.putReady(addr, recapTable('register', 1));

		await session.domainChanged({
			origin: 'own',
			revision: 2,
			addr,
			follow: 'leaving'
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
			],
			total: 1,
			offset: 0,
			limit: 7
		});
		const recapFetch = vi.fn(async (req: { taskId: string }) => recapTable(req.taskId, 2));
		const timeline = fakeTimeline(async () => instanceView());
		const { session, recapCache } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			{ recapFetch }
		);
		await session.load();

		const weigh = registerAddr({ taskId: 'weigh' });
		const register = registerAddr();
		recapCache.putReady(weigh, recapTable('weigh', 1));
		recapCache.putReady(register, recapTable('register', 1));
		const oldRegister = recapCache.get(taskAddressKey(register))?.table;

		await session.domainChanged({
			origin: 'own',
			revision: 2,
			addr: weigh,
			follow: 'advance'
		});

		expect(recapCache.get(taskAddressKey(weigh))?.table.rows[0]?.cells.n).toBe(2);
		expect(recapCache.get(taskAddressKey(register))?.table.rows[0]?.cells.n).toBe(2);
		expect(recapCache.get(taskAddressKey(register))?.status).toBe('ready');
		expect(recapCache.get(taskAddressKey(register))?.table).not.toBe(oldRegister);
	});

	test('domainChanged advance without a view hydrates on instance route', async () => {
		const timeline = fakeTimeline(async () => instanceView());
		const { session, hydrate } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline
		);
		const addr = registerAddr();

		await session.domainChanged({
			origin: 'own',
			revision: 2,
			addr,
			follow: 'advance'
		});

		expect(timeline.loads).toHaveLength(0);
		expect(hydrate).toHaveBeenCalledWith({
			stream: 'pv-recovery',
			instance: '261102-1'
		});
	});

	test('domainChanged advance without a view does nothing on boot route', async () => {
		const timeline = fakeTimeline(async () => bootView());
		const { session, hydrate } = harness({ kind: 'boot', stream: 'pv-recovery' }, timeline);
		const addr = registerAddr();

		await session.domainChanged({
			origin: 'own',
			revision: 2,
			addr,
			follow: 'advance'
		});

		expect(timeline.loads).toHaveLength(0);
		expect(hydrate).not.toHaveBeenCalled();
	});

	test('domainChanged foreign on instance holds an open edited form and says newer data exists', async () => {
		const staleBundle = formBundle();
		const freshBundle = formBundle({ title: 'Register foreign' });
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
		const addr = registerAddr();
		const orgSession = new OrgSession({ hydrate: false, flushOnHide: false, storage: null });
		const draft = orgSession.draftAddress(addr);
		orgSession.seedDraft(draft.taskPath, draft.draftBagInstanceKey, { client: 'seed' });
		orgSession.setDraft(draft.taskPath, draft.draftBagInstanceKey, { client: 'dirty' });
		const { session, model, formCache, hydrate } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			{ formFetch, drafts: sessionDrafts(orgSession) }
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
		expect(formCache.get(taskAddressKey(addr))?.bundle).toBe(staleBundle);
		expect(formCache.get(taskAddressKey(addr))?.stale).toBe(true);
		expect(formCache.get(taskAddressKey(addr))?.draftGeneration).toBe(0);
		expect(session.view?.label).toBe('After foreign');
		expect(hydrate).toHaveBeenCalledWith({
			stream: 'pv-recovery',
			instance: '261102-1',
			background: true
		});
		expect(orgSession.getDraft(draft.taskPath, draft.draftBagInstanceKey)).toEqual({
			client: 'dirty'
		});
		expect(orgSession.hasDirtyDraft(draft.taskPath, draft.draftBagInstanceKey)).toBe(true);

		session.acceptStale(addr);
		expect(formCache.get(taskAddressKey(addr))?.bundle).toBe(freshBundle);
		expect(formCache.get(taskAddressKey(addr))?.stale).toBe(false);
		expect(formCache.get(taskAddressKey(addr))?.draftGeneration).toBe(1);
		expect(orgSession.getDraft(draft.taskPath, draft.draftBagInstanceKey)).toBeNull();
	});

	test('a Commit refused as out of date reloads the timeline with no new revision', async () => {
		const h = connectHarness([
			instanceView('recycling', '261102-1'),
			instanceView('recycling', '261102-1')
		]);
		await h.session.load();
		h.session.connect();

		h.observer!.started();
		h.observer!.settled(null);
		h.observer!.outOfDate!();

		await vi.waitFor(() => expect(h.timeline.loads).toHaveLength(2));
	});

	test('a role refusal brings the roles to offer into the open, edited form', async () => {
		const actingRoles = [
			{ slug: 'logistic', name: 'Logistic' },
			{ slug: 'supervisor', name: 'Supervisor' }
		];
		const view = instanceView('recycling', '261102-1');
		const commits = fakeCommitsPort();
		const h = harness(
			{ kind: 'instance', stream: 'recycling', instance: '261102-1' },
			sequencedTimeline([view, view]),
			{
				formFetch: vi.fn(async () => formBundle({ actingRoles })),
				drafts: { edited: () => true },
				events: fakeDomainEventsPort().port,
				commits: commits.port
			}
		);
		await h.session.load();
		h.session.connect();
		const addr = registerAddr({ stream: 'recycling' });
		h.formCache.putReady(addr, formBundle());
		h.model.setBodyOpen(addr, true);

		commits.observer!.outOfDate!();

		const key = taskAddressKey(addr);
		await vi.waitFor(() => expect(h.formCache.get(key)?.bundle?.actingRoles).toEqual(actingRoles));
		expect(h.formCache.get(key)?.stale).toBeFalsy();
		expect(h.formCache.get(key)?.draftGeneration).toBe(0);
	});

	test('a role refusal on a Start page offers the roles in a form that changed meanwhile', async () => {
		const actingRoles = [
			{ slug: 'logistic', name: 'Logistic' },
			{ slug: 'supervisor', name: 'Supervisor' }
		];
		const view = bootView('recycling');
		const commits = fakeCommitsPort();
		const h = harness({ kind: 'boot', stream: 'recycling' }, sequencedTimeline([view, view]), {
			formFetch: vi.fn(async () => formBundle({ title: 'Fresh', actingRoles })),
			drafts: { edited: () => true },
			events: fakeDomainEventsPort().port,
			commits: commits.port
		});
		await h.session.load();
		h.session.connect();
		const addr = timelineCards(h.session.view!)[0]!.ref!.address;
		const mounted = formBundle();
		h.formCache.putReady(addr, mounted);
		h.model.setBodyOpen(addr, true);

		commits.observer!.outOfDate!();

		const key = taskAddressKey(addr);
		await vi.waitFor(() => expect(h.formCache.get(key)?.stale).toBe(true));
		expect(h.formCache.get(key)?.bundle).toEqual({ ...mounted, actingRoles });
		expect(h.formCache.get(key)?.draftGeneration).toBe(0);
	});

	test.each(['own', 'foreign'] as const)(
		'after an %s Commit only the forms the server still serves are asked for',
		async (origin) => {
			const base = '/app/pv-recovery/i/261102-1';
			const card = (
				substepId: string,
				status: TimelineSubstep['status'],
				orgActionable: boolean,
				href: string,
				formServed = status !== 'done'
			): TimelineSubstep => ({
				substepId,
				title: substepId,
				status,
				orgActionable,
				formServed,
				href
			});
			const view = (subs: TimelineSubstep[]): TimelineView => ({
				...instanceView(),
				steps: [{ ...instanceView().steps[0]!, substeps: subs }]
			});
			const done = `${base}/intake/261102-1/register`;
			const open = `${base}/intake/261102-1/check`;
			const upcoming = `${base}/intake/261102-1/seal`;
			const rowStart = `${base}/lot/new/weigh?seed.lotId=L1`;
			const lockedStart = `${base}/lot/new/weigh?seed.lotId=L2`;
			// A later Task of a row not started yet: the server previews it.
			const laterOfRow = `${base}/lot/new/tare?seed.lotId=L2`;
			const before = view([
				card('register', 'todo', true, done),
				card('check', 'todo', true, open),
				card('seal', 'upcoming', false, upcoming),
				card('weigh', 'todo', true, rowStart),
				card('weigh2', 'todo', true, lockedStart),
				card('tare', 'upcoming', false, laterOfRow)
			]);
			const after = view([
				card('register', 'done', false, done),
				card('check', 'todo', true, open),
				card('seal', 'upcoming', false, upcoming),
				// The started row moved to its Job instance; the other row is locked now.
				card('weigh', 'done', false, `${base}/lot/L1/weigh`),
				card('weigh2', 'upcoming', false, lockedStart, false),
				card('tare', 'upcoming', false, laterOfRow)
			]);
			const formFetch = vi.fn(async (req) => formBundle({ taskId: req.taskId }));
			const { session, formCache } = harness(
				{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
				sequencedTimeline([before, after]),
				{ formFetch }
			);
			await session.load();
			const refs = formRefsFromTimeline(before, { isBodyOpen: () => false, orphan: null });
			for (const { address, seed } of refs) formCache.putReady(address, formBundle(), seed);
			const seal = registerAddr({ taskId: 'seal' });
			formCache.putReady(seal, formBundle());
			const tare = timelineCards(before).find((c) => c.sub.substepId === 'tare')!.ref!;
			formCache.putReady(tare.address, formBundle(), tare.seed);

			await session.domainChanged(
				origin === 'own'
					? { origin, revision: 2, addr: registerAddr(), follow: 'stay' }
					: { origin, revision: 2 }
			);

			expect(formFetch.mock.calls.map(([req]) => req.taskId).sort()).toEqual([
				'check',
				'seal',
				'tare'
			]);
		}
	);

	describe('held forms', () => {
		const route: TimelineRoute = {
			kind: 'instance',
			stream: 'pv-recovery',
			instance: '261102-1'
		};
		const addr = registerAddr();
		const key = taskAddressKey(addr);

		function withCard(over: Partial<TimelineSubstep>, revision = 2): TimelineView {
			const view = instanceView('pv-recovery', '261102-1', revision);
			view.steps[0]!.substeps![0] = { ...view.steps[0]!.substeps![0]!, ...over };
			return view;
		}

		async function openForm(
			next: TimelineView,
			opts: {
				edited?: boolean;
				formFetch?: TaskFormPort['fetch'];
				drafts?: TimelineDrafts;
				dropPrefill?: TimelineDrafts['dropPrefill'];
			} = {}
		) {
			const mounted = formBundle();
			const discard = vi.fn();
			const h = harness(
				route,
				sequencedTimeline([instanceView('pv-recovery', '261102-1', 1), next]),
				{
					formFetch: vi.fn(opts.formFetch ?? (async () => formBundle({ title: 'Fresh' }))),
					drafts: opts.drafts ?? {
						edited: () => opts.edited ?? false,
						discard,
						forgetRefusal: () => {},
						...(opts.dropPrefill ? { dropPrefill: opts.dropPrefill } : {})
					}
				}
			);
			await h.session.load();
			h.formCache.putReady(addr, mounted);
			h.model.setBodyOpen(addr, true);
			return { ...h, mounted, discard };
		}

		test('someone else wrote: an open form is held even with nothing typed', async () => {
			const h = await openForm(withCard({}));
			await h.session.domainChanged({ origin: 'foreign', revision: 2 });
			expect(h.formCache.get(key)?.bundle).toBe(h.mounted);
			expect(h.formCache.get(key)?.stale).toBe(true);
		});

		test('own Commit on another Task: edits are held, an untouched form refreshes', async () => {
			for (const edited of [true, false]) {
				for (const change of [{ follow: 'advance' }, { follow: 'stay' }] as const) {
					const h = await openForm(withCard({}), { edited });
					await h.session.ownCommitMoved({
						addr: registerAddr({ taskId: 'seal' }),
						revision: 2,
						...change
					});
					expect(h.formCache.get(key)?.stale ?? false).toBe(edited);
					expect(h.formCache.get(key)?.bundle?.title).toBe(edited ? 'Register' : 'Fresh');
				}
			}
		});

		test('an open preview of a blocked Task takes the newest data without a notice', async () => {
			const blocked = withCard({ status: 'upcoming', orgActionable: false }, 1);
			const h = harness(route, sequencedTimeline([blocked, withCard({})]), {
				formFetch: async () => formBundle({ title: 'Fresh' })
			});
			await h.session.load();
			h.formCache.putReady(addr, formBundle());
			h.model.setBodyOpen(addr, true);
			await h.session.domainChanged({ origin: 'foreign', revision: 2 });
			expect(h.formCache.get(key)?.bundle?.title).toBe('Fresh');
			expect(h.formCache.get(key)?.stale).toBe(false);
			expect(h.formCache.get(key)?.unsubmittable ?? false).toBe(false);
		});

		test('own Commit of the held form ends the hold', async () => {
			const h = await openForm(withCard({}), { edited: true });
			await h.session.domainChanged({ origin: 'foreign', revision: 2 });
			expect(h.formCache.get(key)?.stale).toBe(true);
			await h.session.ownCommitMoved({ addr, follow: 'advance', revision: 3 });
			expect(h.formCache.get(key)?.stale).toBe(false);
			expect(h.formCache.get(key)?.bundle?.title).toBe('Fresh');
		});

		test('closing the body takes the newest data and keeps the Draft', async () => {
			const h = await openForm(withCard({}), { edited: true });
			await h.session.domainChanged({ origin: 'foreign', revision: 2 });
			h.session.releaseClosedForms();
			expect(h.formCache.get(key)?.stale).toBe(true);

			h.model.setBodyOpen(addr, false);
			h.session.releaseClosedForms();
			expect(h.formCache.get(key)?.stale).toBe(false);
			expect(h.formCache.get(key)?.bundle?.title).toBe('Fresh');
			expect(h.discard).not.toHaveBeenCalled();
		});

		test('Task completed by someone else: the form stays, marked, and the status is live', async () => {
			const h = await openForm(
				withCard({ status: 'done', orgActionable: false, formServed: false }),
				{
					edited: true,
					formFetch: async () => {
						throw new Error('forbidden');
					}
				}
			);
			await h.session.domainChanged({ origin: 'foreign', revision: 2 });
			expect(h.formCache.get(key)?.bundle).toBe(h.mounted);
			expect(h.formCache.get(key)?.unsubmittable).toBe(true);
			expect(h.session.view?.steps[0]?.substeps?.[0]?.status).toBe('done');

			h.session.acceptStale(addr);
			expect(h.discard).toHaveBeenCalledWith(addr, {});
			expect(h.formCache.get(key)).toBeUndefined();
		});

		test('a Task that opens again can be submitted again', async () => {
			const h = harness(
				route,
				sequencedTimeline([
					withCard({}, 1),
					withCard({ status: 'idle', orgActionable: false }, 2),
					withCard({}, 3)
				]),
				{ formFetch: async () => formBundle(), drafts: { edited: () => true } }
			);
			await h.session.load();
			h.formCache.putReady(addr, formBundle());
			h.model.setBodyOpen(addr, true);
			await h.session.domainChanged({ origin: 'foreign', revision: 2 });
			expect(h.formCache.get(key)?.unsubmittable).toBe(true);
			await h.session.domainChanged({ origin: 'foreign', revision: 3 });
			expect(isHeldForm(h.formCache.get(key))).toBe(false);
			expect(h.formCache.get(key)?.draftGeneration).toBe(0);
		});

		test('Start taken by someone else: typed form keeps its card until released', async () => {
			const seed = { lotId: 'L1' };
			const base = '/app/pv-recovery/i/261102-1/lot';
			const lotView = (href: string, revision: number): TimelineView => ({
				...instanceView('pv-recovery', '261102-1', revision),
				steps: [
					{
						stepId: '2',
						title: 'Lots',
						substepCount: 1,
						expanded: true,
						rows: [
							{
								id: 'L1',
								label: 'L1',
								expanded: true,
								substeps: [
									{
										substepId: 'lot.weigh',
										title: 'Weigh',
										status: 'todo',
										orgActionable: true,
										formServed: true,
										href
									}
								]
							}
						]
					}
				]
			});
			const startHref = `${base}/new/weigh?seed.lotId=L1`;
			const startedHref = `${base}/L1/weigh`;
			const start = registerAddr({ jobId: 'lot', jobInstanceId: 'new', taskId: 'weigh' });
			const started = registerAddr({ jobId: 'lot', jobInstanceId: 'L1', taskId: 'weigh' });
			const h = harness(
				route,
				sequencedTimeline([lotView(startHref, 1), lotView(startedHref, 2)]),
				{ formFetch: async () => formBundle(), drafts: { edited: () => true } }
			);
			await h.session.load();
			const mounted = formBundle({ title: 'Start' });
			h.formCache.putReady(start, mounted, seed);
			h.model.setBodyOpen(start, true, seed);
			const card = () => h.session.view?.steps[0]?.rows?.[0]?.substeps[0];

			await h.session.domainChanged({ origin: 'foreign', revision: 2 });
			expect(card()?.href).toBe(startHref);
			expect(card()?.orgActionable).toBe(false);
			expect(h.formCache.get(formEntryKey(start, seed))?.unsubmittable).toBe(true);
			expect(h.formCache.get(formEntryKey(start, seed))?.bundle).toBe(mounted);

			h.session.acceptStale(start, seed);
			expect(card()?.href).toBe(startedHref);
			expect(h.model.isBodyOpen(started)).toBe(true);
			expect(h.model.isBodyOpen(start, seed)).toBe(false);
		});

		test('putNextForm leaves an open edited form mounted and offers the newer one', async () => {
			const next = formBundle({ title: 'Next' });
			const h = await openForm(withCard({}), { edited: true });
			h.session.putNextForm(addr, next);
			expect(h.formCache.get(key)?.bundle).toBe(h.mounted);
			expect(h.formCache.get(key)?.stale).toBe(true);
			await h.session.acceptStale(addr);
			expect(h.formCache.get(key)?.bundle).toBe(next);
		});

		describe('the message of a refused Commit', () => {
			const other = registerAddr({ taskId: 'seal' });

			async function refused(formFetch?: TaskFormPort['fetch']) {
				const orgSession = new OrgSession({
					hydrate: false,
					flushOnHide: false,
					storage: null,
					commit: {
						commit: async () => {
							throw new CommitDomainError('refused', 409, 'data-changed', {});
						}
					}
				});
				const both = withCard({});
				const step = both.steps[0]!;
				step.substeps!.push({
					...step.substeps![0]!,
					substepId: 'intake.seal',
					href: '/app/pv-recovery/i/261102-1/intake/261102-1/seal'
				});
				const h = await openForm(both, {
					drafts: { ...sessionDrafts(orgSession), edited: () => true },
					formFetch
				});
				h.formCache.putReady(other, formBundle({ taskId: 'seal' }));
				h.model.setBodyOpen(other, true);
				await h.session.domainChanged({ origin: 'foreign', revision: 2 });
				expect(isHeldForm(h.formCache.get(taskAddressKey(other)))).toBe(true);
				const d = orgSession.draftAddress(addr, {});
				await orgSession.commit({
					stream: addr.stream,
					taskPath: d.taskPath,
					jobInstanceId: addr.jobInstanceId,
					draftBagInstanceKey: d.draftBagInstanceKey,
					value: {}
				});
				expect(orgSession.commitRefusal).not.toBeNull();
				return { ...h, orgSession };
			}

			const failsOnce = () => {
				let failing = false;
				return {
					fail: (on: boolean) => (failing = on),
					fetch: async () => {
						if (failing) throw new Error('offline');
						return formBundle({ title: 'Fresh' });
					}
				};
			};

			test('survives the reload it causes, not another page', async () => {
				const h = await refused();
				await h.session.reload();
				await h.session.load();
				expect(h.orgSession.commitRefusal).not.toBeNull();
				h.session.setRoute({ ...route, instance: '261102-2' });
				await h.session.load();
				expect(h.orgSession.commitRefusal).toBeNull();
				expect(h.orgSession.commitError).toBeNull();
			});

			test('leaves when another timeline opens on another stream', async () => {
				const h = await refused();
				const next = harness(
					{ kind: 'boot', stream: 'recycling' },
					sequencedTimeline([instanceView('recycling', '', 1)]),
					{ drafts: sessionDrafts(h.orgSession) }
				);
				await next.session.load();
				expect(h.orgSession.commitRefusal).toBeNull();
			});

			test('leaves when that form takes the newest data, not another one', async () => {
				const h = await refused();
				await h.session.acceptStale(other);
				expect(h.orgSession.commitRefusal).not.toBeNull();
				await h.session.acceptStale(addr);
				expect(h.orgSession.commitRefusal).toBeNull();
				expect(h.orgSession.commitError).toBeNull();
			});

			test('stays when the newest data could not be loaded', async () => {
				const form = failsOnce();
				form.fail(true);
				const h = await refused(form.fetch);
				expect(h.formCache.get(key)?.refreshFailed).toBe(true);
				expect(h.formCache.get(taskAddressKey(other))?.refreshFailed).toBe(true);
				await h.session.acceptStale(addr);
				expect(h.orgSession.commitRefusal).not.toBeNull();
				form.fail(false);
				await h.session.acceptStale(addr);
				expect(h.orgSession.commitRefusal).toBeNull();
			});

			test('leaves when that form is discarded, not another one', async () => {
				const h = await refused();
				h.session.formDiscarded(other);
				expect(h.orgSession.commitRefusal).not.toBeNull();
				h.session.formDiscarded(addr);
				expect(h.orgSession.commitRefusal).toBeNull();
				expect(h.formCache.get(key)?.stale).toBe(false);
			});

			test('leaves when that form is closed and takes the newest data', async () => {
				const h = await refused();
				h.model.setBodyOpen(other, false);
				h.session.releaseClosedForms();
				await vi.waitFor(() => expect(h.formCache.get(taskAddressKey(other))?.stale).toBe(false));
				expect(h.orgSession.commitRefusal).not.toBeNull();
				h.model.setBodyOpen(addr, false);
				h.session.releaseClosedForms();
				await vi.waitFor(() => expect(h.orgSession.commitRefusal).toBeNull());
			});
		});

		describe('whose Commit ended the work', () => {
			const own = { instance: '261102-1', revision: 2 };
			const ended = (revision: number): TimelineView => ({
				...instanceView('pv-recovery', '261102-1', revision),
				outcome: { label: 'Closed', reason: '', by: '', at: '', atHuman: '' }
			});

			async function afterCommit(...views: TimelineView[]) {
				const h = harness(
					route,
					sequencedTimeline([instanceView('pv-recovery', '261102-1', 1), ...views])
				);
				await h.session.load();
				h.session.ownCommit(own);
				for (let n = 0; n < views.length; n++) await h.session.reload();
				return h;
			}

			test('mine: the reload after it shows the end', async () => {
				const h = await afterCommit(ended(2));
				expect(h.session.endedByOwnCommit).toBe(true);
			});

			test('a colleague: it shows my Commit and no end, and a later one ends it', async () => {
				const h = await afterCommit(instanceView('pv-recovery', '261102-1', 2), ended(3));
				expect(h.session.endedByOwnCommit).toBe(false);
			});
		});

		describe('own Commit', () => {
			const lots = (...hrefs: string[]) => ({
				stepId: '2',
				title: 'Lots',
				substepCount: hrefs.length,
				expanded: true,
				rows: [
					{
						id: 'L1',
						label: 'L1',
						expanded: true,
						substeps: hrefs.map((href, i) => ({
							substepId: `lot.weigh${i}`,
							title: 'Weigh',
							status: 'todo' as const,
							orgActionable: true,
							formServed: true,
							href
						}))
					}
				]
			});
			const lotView = (href: string, revision: number): TimelineView => ({
				...instanceView('pv-recovery', '261102-1', revision),
				steps: [lots(href)]
			});
			const base = '/app/pv-recovery/i/261102-1/lot';
			const seed = { lotId: 'L1' };
			const start = registerAddr({ jobId: 'lot', jobInstanceId: 'new', taskId: 'weigh' });
			const minted = registerAddr({ jobId: 'lot', jobInstanceId: 'L1', taskId: 'weigh' });
			const startKey = formEntryKey(start, seed);

			test.each([
				{ staleBefore: true, foreignToo: false },
				{ staleBefore: false, foreignToo: true },
				{ staleBefore: true, foreignToo: true }
			])(
				'minting from a seeded Start lands on the new instance: %o',
				async ({ staleBefore, foreignToo }) => {
					const startView = lotView(`${base}/new/weigh?seed.lotId=L1`, 1);
					const mintedView = lotView(`${base}/L1/weigh`, 3);
					const orgSession = new OrgSession({ hydrate: false, flushOnHide: false, storage: null });
					const bag = orgSession.draftAddress(start, seed);
					let n = 0;
					const h = harness(
						route,
						sequencedTimeline(
							staleBefore ? [startView, startView, mintedView] : [startView, mintedView]
						),
						{
							formFetch: async () => formBundle({ title: `Fetched ${(n += 1)}` }),
							drafts: sessionDrafts(orgSession)
						}
					);
					await h.session.load();
					h.formCache.putReady(start, formBundle({ title: 'Start' }), seed);
					h.model.setBodyOpen(start, true, seed);
					orgSession.setDraft(bag.taskPath, bag.draftBagInstanceKey, { kg: 1 });
					if (staleBefore) {
						await h.session.domainChanged({ origin: 'foreign', revision: 2 });
						expect(h.formCache.get(startKey)?.stale).toBe(true);
					}

					orgSession.clearDraft(bag.taskPath, bag.draftBagInstanceKey);
					if (foreignToo) void h.session.domainChanged({ origin: 'foreign', revision: 3 });
					h.session.putNextForm(minted, formBundle({ title: 'Minted' }));
					h.model.select(minted);
					await h.session.ownCommitMoved({
						addr: start,
						seed,
						landed: minted,
						follow: 'stay',
						revision: 3
					});

					const card = h.session.view?.steps[0]?.rows?.[0]?.substeps[0];
					expect(card?.href).toBe(`${base}/L1/weigh`);
					expect(card?.orgActionable).toBe(true);
					expect(isHeldForm(h.formCache.get(startKey))).toBe(false);
					const form = h.formCache.get(taskAddressKey(minted));
					expect(isHeldForm(form)).toBe(false);
					expect(form?.bundle?.title).toMatch(/^Fetched/);
				}
			);

			test('typing on in the minted form is not lost to the refresh', async () => {
				const h = harness(route, sequencedTimeline([lotView(`${base}/L1/weigh`, 1)]), {
					formFetch: async () => formBundle({ title: 'Fresh' }),
					drafts: { edited: (addr) => addr.jobInstanceId === 'L1' }
				});
				await h.session.load();
				const mounted = formBundle({ title: 'Minted' });
				h.session.putNextForm(minted, mounted);
				h.model.select(minted);
				await h.session.ownCommitMoved({
					addr: start,
					seed,
					landed: minted,
					follow: 'stay',
					revision: 2
				});
				expect(h.formCache.get(taskAddressKey(minted))?.bundle).toBe(mounted);
				expect(h.formCache.get(taskAddressKey(minted))?.stale).toBe(true);
			});

			test('the submitted form reopens empty even when its data did not change', async () => {
				for (const follow of ['stay', 'advance'] as const) {
					const h = await openForm(withCard({}), { formFetch: async () => formBundle() });
					await h.session.ownCommitMoved({ addr, follow, revision: 2 });
					expect(h.formCache.get(key)?.draftGeneration).toBe(1);
				}
			});

			test('advancing to an open, stale, untouched form reopens it on the newest data', async () => {
				const next = formBundle({ title: 'From the Commit' });
				const dropPrefill = vi.fn();
				const h = await openForm(withCard({}), { formFetch: async () => next, dropPrefill });
				h.formFetch.mockImplementationOnce(async () => formBundle({ title: 'Foreign' }));
				await h.session.domainChanged({ origin: 'foreign', revision: 2 });
				expect(h.formCache.get(key)?.stale).toBe(true);

				h.session.putNextForm(addr, next);
				await h.session.ownCommitMoved({
					addr: registerAddr({ taskId: 'seal' }),
					follow: 'advance',
					revision: 3
				});
				expect(h.formCache.get(key)?.bundle).toBe(next);
				expect(h.formCache.get(key)?.draftGeneration).toBe(1);
				expect(isHeldForm(h.formCache.get(key))).toBe(false);
				expect(dropPrefill).toHaveBeenCalledWith(addr, {});
			});

			test('a held form nobody typed in refreshes quietly', async () => {
				const h = await openForm(withCard({}));
				h.formFetch.mockImplementationOnce(async () => formBundle({ title: 'Foreign' }));
				await h.session.domainChanged({ origin: 'foreign', revision: 2 });
				expect(h.formCache.get(key)?.stale).toBe(true);
				await h.session.ownCommitMoved({
					addr: registerAddr({ taskId: 'seal' }),
					follow: 'advance',
					revision: 3
				});
				expect(isHeldForm(h.formCache.get(key))).toBe(false);
				expect(h.formCache.get(key)?.bundle?.title).toBe('Fresh');
			});

			test('an untouched form drops its old prefill', async () => {
				const orgSession = new OrgSession({ hydrate: false, flushOnHide: false, storage: null });
				const bag = orgSession.draftAddress(addr);
				const h = await openForm(withCard({}), { drafts: sessionDrafts(orgSession) });
				orgSession.seedDraft(bag.taskPath, bag.draftBagInstanceKey, { kg: 1 });
				await h.session.ownCommitMoved({
					addr: registerAddr({ taskId: 'seal' }),
					follow: 'stay',
					revision: 2
				});
				expect(h.formCache.get(key)?.bundle?.title).toBe('Fresh');
				expect(orgSession.getDraft(bag.taskPath, bag.draftBagInstanceKey)).toBeNull();
			});

			test.each(['ready', 'error'])(
				'once + stay unblocks a Task whose preview was %s: its form is fetched again',
				async (preview) => {
					const blocked = withCard({ status: 'upcoming', orgActionable: false }, 1);
					const formFetch = vi.fn<TaskFormPort['fetch']>(async () => {
						if (preview === 'error') throw new Error('refused');
						return formBundle({ title: 'Preview' });
					});
					const h = harness(route, sequencedTimeline([blocked, withCard({})]), { formFetch });
					await h.session.load();
					h.model.setBodyOpen(addr, true);
					h.formCache.enqueue([addr]);
					await vi.waitFor(() => expect(h.formCache.get(key)?.status).toBe(preview));

					formFetch.mockImplementation(async () => formBundle({ title: 'Live' }));
					await h.session.ownCommitMoved({
						addr: registerAddr({ taskId: 'seal' }),
						follow: 'stay',
						revision: 2
					});
					expect(h.formCache.get(key)?.bundle?.title).toBe('Live');
					expect(isHeldForm(h.formCache.get(key))).toBe(false);
				}
			);
		});

		describe('failed refresh', () => {
			async function failedForm() {
				const orgSession = new OrgSession({ hydrate: false, flushOnHide: false, storage: null });
				const bag = orgSession.draftAddress(addr);
				const h = await openForm(withCard({}), { drafts: sessionDrafts(orgSession) });
				orgSession.setDraft(bag.taskPath, bag.draftBagInstanceKey, { kg: 1 });
				h.formFetch.mockImplementation(async () => {
					throw new Error('offline');
				});
				await h.session.domainChanged({ origin: 'foreign', revision: 2 });
				const typed = () => orgSession.getDraft(bag.taskPath, bag.draftBagInstanceKey);
				return { ...h, typed };
			}

			test('does not claim newer data, and loading keeps the typed values until it succeeds', async () => {
				const h = await failedForm();
				expect(h.formCache.get(key)?.stale ?? false).toBe(false);
				expect(h.formCache.get(key)?.refreshFailed).toBe(true);

				await h.session.acceptStale(addr);
				expect(h.formCache.get(key)?.bundle).toBe(h.mounted);
				expect(h.formCache.get(key)?.refreshFailed).toBe(true);
				expect(h.typed()).toEqual({ kg: 1 });

				h.formFetch.mockImplementation(async () => formBundle({ title: 'Fresh' }));
				await h.session.acceptStale(addr);
				expect(h.formCache.get(key)?.bundle?.title).toBe('Fresh');
				expect(isHeldForm(h.formCache.get(key))).toBe(false);
				expect(h.typed()).toBeNull();
			});

			test('loading that finds the same form keeps what was typed', async () => {
				const h = await failedForm();
				h.formFetch.mockImplementation(async () => formBundle());
				await h.session.acceptStale(addr);
				expect(isHeldForm(h.formCache.get(key))).toBe(false);
				expect(h.typed()).toEqual({ kg: 1 });
			});

			test('a stale form whose next fetch fails loads again instead of using the older copy', async () => {
				const h = await openForm(withCard({}), { edited: true });
				await h.session.domainChanged({ origin: 'foreign', revision: 2 });
				h.formFetch.mockImplementationOnce(async () => {
					throw new Error('offline');
				});
				await h.session.domainChanged({ origin: 'foreign', revision: 3 });
				h.formFetch.mockImplementation(async () => formBundle({ title: 'Newest' }));
				await h.session.acceptStale(addr);
				expect(h.formCache.get(key)?.bundle?.title).toBe('Newest');
			});

			test('reopened while the closed form still loads: held, not swapped', async () => {
				const h = await failedForm();
				let land!: (b: TaskFormBundle) => void;
				h.formFetch.mockImplementation(() => new Promise((resolve) => (land = resolve)));
				h.model.setBodyOpen(addr, false);
				h.session.releaseClosedForms();
				h.model.setBodyOpen(addr, true);
				land(formBundle({ title: 'Fresh' }));
				await vi.waitFor(() => expect(h.formCache.get(key)?.stale).toBe(true));
				expect(h.formCache.get(key)?.bundle).toBe(h.mounted);
			});
		});
	});

	test('domainChanged foreign on closed body soft-swaps without stale', async () => {
		const staleBundle = formBundle();
		const freshBundle = formBundle({ title: 'Register foreign' });
		const formFetch = vi.fn(async () => freshBundle);
		const first = instanceView('pv-recovery', '261102-1', 1);
		const second = { ...first, label: 'After foreign', revision: 2 };
		let n = 0;
		const timeline = fakeTimeline(async () => {
			n += 1;
			return n === 1 ? first : second;
		});
		const dropPrefill = vi.fn();
		const { session, formCache } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			{ formFetch, drafts: { dropPrefill } }
		);
		await session.load();

		const addr = registerAddr();
		formCache.putReady(addr, staleBundle);

		await session.domainChanged({ origin: 'foreign', revision: 2 });

		expect(formCache.get(taskAddressKey(addr))?.status).toBe('ready');
		expect(formCache.get(taskAddressKey(addr))?.bundle).toBe(freshBundle);
		expect(formCache.get(taskAddressKey(addr))?.stale).not.toBe(true);
		expect(dropPrefill).toHaveBeenCalledWith(addr, {});
	});

	test('domainChanged own advance soft-swaps ready forms (chromeDisplay freshness)', async () => {
		const staleBundle = formBundle({ title: 'Weight check stale' });
		const freshBundle = formBundle({ title: 'Weight check fresh' });
		const formFetch = vi.fn(async () => freshBundle);
		const first = instanceView('pv-recovery', '261102-1', 1);
		const second = { ...first, label: 'After advance', revision: 2 };
		let n = 0;
		const timeline = fakeTimeline(async () => {
			n += 1;
			return n === 1 ? first : second;
		});
		const dropPrefill = vi.fn();
		const { session, formCache } = harness(
			{ kind: 'instance', stream: 'pv-recovery', instance: '261102-1' },
			timeline,
			{ formFetch, drafts: { dropPrefill } }
		);
		await session.load();

		const addr = registerAddr();
		formCache.putReady(addr, staleBundle);

		await session.domainChanged({
			origin: 'own',
			revision: 2,
			addr,
			follow: 'advance'
		});

		expect(formCache.get(taskAddressKey(addr))?.status).toBe('ready');
		expect(formCache.get(taskAddressKey(addr))?.bundle).toBe(freshBundle);
		expect(formCache.get(taskAddressKey(addr))?.stale).not.toBe(true);
		expect(dropPrefill).toHaveBeenCalledWith(addr, {});
		expect(session.view?.label).toBe('After advance');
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

		const readyAddr = registerAddr({
			instance: '',
			jobInstanceId: '',
			taskId: 'truckArrive'
		});
		formCache.putReady(
			readyAddr,
			formBundle({
				taskId: 'truckArrive',
				jobInstanceId: '',
				title: 'Truck'
			})
		);

		await session.domainChanged({ origin: 'foreign', revision: 2 });

		expect(session.view?.label).toBe('Boot after foreign');
		expect(timeline.loads).toHaveLength(2);
		expect(hydrate).not.toHaveBeenCalled();
		expect(formFetch).not.toHaveBeenCalled();
		expect(formCache.get(taskAddressKey(readyAddr))?.status).toBe('ready');
		expect(formCache.get(taskAddressKey(readyAddr))?.bundle?.title).toBe('Truck');
	});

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

		const addr = registerAddr({ stream: 'recycling' });
		const moved = h.session.ownCommitMoved({
			addr,
			follow: 'stay',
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

		const addr = registerAddr({ stream: 'recycling' });
		await h.session.ownCommitMoved({
			addr,
			follow: 'stay',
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

	test('setRoute + load with lower revision re-baselines so remote tips foreign-refresh', async () => {
		// TimelineSession is reused across streams; load must absolute-reset known so a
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
		const events = fakeDomainEventsPort();
		const { session } = harness(
			{ kind: 'instance', stream: 'recycling', instance: '261102-1' },
			timeline,
			{ events: events.port, commits: noopCommits() }
		);

		await session.load();
		expect(session.view?.revision).toBe(5);
		session.connect();

		session.setRoute({ kind: 'instance', stream: 'recycling', instance: '261102-2' });
		await session.load();
		expect(session.view?.revision).toBe(1);
		expect(timeline.loads).toHaveLength(2);

		events.onRevision!(2);
		await vi.waitFor(() => {
			expect(timeline.loads).toHaveLength(3);
		});
		expect(session.view?.label).toBe('After foreign');
		expect(session.view?.revision).toBe(2);
	});

	test('own stay: lagging timeline reset must not make SSE echo mark form stale', async () => {
		// Pesa bancale path: stay+many remount, body still open (done-band / reopen Add).
		// If reload paints an older revision than noteOwn, reset must not rewind known
		// or the Commit's own SSE becomes "another operator" stale.
		const first = instanceView('recycling', '261102-1', 1);
		const lagging = { ...first, label: 'Lagging', revision: 1 };
		const remountBundle = formBundle({
			jobInstanceId: '261102-1',
			title: 'Pesa remount',
			schema: { type: 'object', properties: {} }
		});
		const formFetch = vi.fn(async () => remountBundle);
		const timeline = sequencedTimeline([first, lagging]);
		const events = fakeDomainEventsPort();
		const { session, formCache, model } = harness(
			{ kind: 'instance', stream: 'recycling', instance: '261102-1' },
			timeline,
			{
				formFetch,
				events: events.port,
				commits: noopCommits()
			}
		);
		const addr = registerAddr({ stream: 'recycling' });
		await session.load();
		session.connect();
		formCache.putReady(addr, { ...remountBundle, title: 'Before' });
		model.setBodyOpen(addr, true);

		const moved = session.ownCommitMoved({
			addr,
			follow: 'stay',
			revision: 2
		});
		await moved;
		expect(formCache.get(taskAddressKey(addr))?.status).toBe('ready');
		expect(formCache.get(taskAddressKey(addr))?.stale).not.toBe(true);

		events.onRevision!(2);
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
		const events = fakeDomainEventsPort();
		const { session } = harness(
			{ kind: 'instance', stream: 'recycling', instance: '261102-1' },
			timeline,
			{ events: events.port, commits: noopCommits() }
		);
		await session.load();
		session.connect();

		events.onRevision!(2);
		await vi.waitFor(() => {
			expect(timeline.loads).toHaveLength(2);
		});
		expect(session.view?.revision).toBe(1);
		expect(session.view?.label).toBe(first.label);

		events.onRevision!(2);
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

		const staleBundle = formBundle();
		const freshBundle = formBundle({ title: 'Register next' });
		const formFetch = vi.fn(async () => freshBundle);

		const { session, formCache, model } = harness(
			{ kind: 'instance', stream: 'recycling', instance: '261102-1' },
			timeline,
			{ formFetch }
		);

		await session.load();

		const addr = registerAddr({ stream: 'recycling' });
		formCache.putReady(addr, staleBundle);
		model.setBodyOpen(addr, true);

		const own = session.ownCommitMoved({
			addr,
			follow: 'stay',
			revision: 2
		});
		const foreign = session.domainChanged({ origin: 'foreign', revision: 3 });
		await Promise.all([own, foreign]);

		expect(timeline.loads).toHaveLength(2);
		expect(session.view?.label).toBe('Batched');
		expect(formCache.get(taskAddressKey(addr))?.stale).not.toBe(true);
		expect(formCache.get(taskAddressKey(addr))?.bundle).toBe(freshBundle);
	});

	test('same-tick own stay plus foreign soft-remounts (ready paint, then draft bump)', async () => {
		const first = instanceView('recycling', '261102-1', 1);
		const second = { ...first, label: 'Remount batch', revision: 3 };
		let n = 0;
		const timeline = fakeTimeline(async () => {
			n += 1;
			return n === 1 ? first : second;
		});

		const readyBundle = formBundle();
		const remounted = formBundle({ title: 'Register remounted' });
		let resolveForm!: (b: TaskFormBundle) => void;
		const formFetch = vi.fn(
			() =>
				new Promise<TaskFormBundle>((resolve) => {
					resolveForm = resolve;
				})
		);

		const { session, formCache, model } = harness(
			{ kind: 'instance', stream: 'recycling', instance: '261102-1' },
			timeline,
			{ formFetch }
		);

		await session.load();

		const addr = registerAddr({ stream: 'recycling' });
		formCache.putReady(addr, readyBundle);
		model.setBodyOpen(addr, true);

		const own = session.ownCommitMoved({
			addr,
			follow: 'stay',
			revision: 2
		});
		const foreign = session.domainChanged({ origin: 'foreign', revision: 3 });

		await vi.waitFor(() => expect(formFetch).toHaveBeenCalled());
		// Remount wins the batch but keeps ready paint (no skeleton flash).
		expect(formCache.get(taskAddressKey(addr))?.status).toBe('ready');
		expect(formCache.get(taskAddressKey(addr))?.bundle).toBe(readyBundle);
		expect(formCache.get(taskAddressKey(addr))?.stale).not.toBe(true);
		expect(formCache.get(taskAddressKey(addr))?.draftGeneration).toBe(0);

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

		const events = fakeDomainEventsPort();
		const { session } = harness(
			{ kind: 'instance', stream: 'recycling', instance: '261102-1' },
			timeline,
			{ events: events.port, commits: noopCommits() }
		);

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
		events.onRevision!(3);
		await new Promise((r) => setTimeout(r, 0));
		expect(timeline.loads).toHaveLength(loadsAfter);
		expect(session.view?.label).toBe('Newer reload');
	});
});

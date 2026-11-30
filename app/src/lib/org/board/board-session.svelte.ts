import type { CommitOutcome } from '../commit-port.js';
import type { DomainEventsPort } from '../domain-events-port.js';
import type { TaskFormBundle } from '../form/task-form-bundle.js';
import type { CommitObserver } from '../session.svelte.js';
import { taskAddressKey, type TaskAddress } from '../task-address.js';
import type { TimelineLoadQuery, TimelinePort } from '../timeline/timeline-port.js';
import type { TimelineView } from '../timeline/types.js';
import type { DomainChange, OwnDomainChange } from './board-refresh-plan.js';
import { planBoardRefresh, type BoardRefreshPlan } from './board-refresh-plan.js';
import type { BoardFormCache } from './board-form-cache.svelte.js';
import type { BoardRecapCache } from './board-recap-cache.svelte.js';
import type { BoardTimelineModel } from './board-timeline-model.svelte.js';
import type { BoardTaskFocus } from './board-url.js';
import { createDomainChangeTracker } from './domain-change-tracker.js';

/** Route-edge scope: boot (Play / not-instanced) or minted stream instance. */
export type BoardScope =
	{ kind: 'boot'; stream: string } | { kind: 'instance'; stream: string; instance: string };

export type AdoptInstanceOptions = {
	focus?: BoardTaskFocus | null;
	bundleAddr?: TaskAddress;
	bundle?: CommitOutcome['nextTaskFormBundle'] | TaskFormBundle | null;
};

export type NavigateToInstance = (args: {
	stream: string;
	instance: string;
	focus?: BoardTaskFocus | null;
}) => Promise<void>;

export type BoardSessionOptions = {
	scope: BoardScope;
	timeline: TimelinePort;
	model: BoardTimelineModel;
	formCache: BoardFormCache;
	recapCache: BoardRecapCache;
	navigateToInstance: NavigateToInstance;
	hydrate?: (args: { stream: string; instance: string; background?: boolean }) => void;
	dropSeededDraft?: (addr: TaskAddress) => void;
	events?: DomainEventsPort;
	commits?: { observeCommits(observer: CommitObserver): () => void };
};

export type OwnCommitMoved = {
	addr: TaskAddress;
	follow: OwnDomainChange['follow'];
	submitMany?: boolean;
	revision: number | null;
};

export type BoardSession = {
	readonly scope: BoardScope;
	readonly scopeKey: string;
	view: TimelineView | null;
	loading: boolean;
	error: string;
	load(): Promise<void>;
	reload(): Promise<void>;
	/**
	 * The Domain changed (own Commit or foreign tip). Refreshes the projections
	 * planBoardRefresh selects. Resolves when form remount/revalidate, recap
	 * revalidate, and timeline reload for that plan have settled.
	 */
	domainChanged(change: DomainChange): Promise<void>;
	/**
	 * Own Commit follow intent → same Domain-change ingress without exposing the union.
	 */
	ownCommitMoved(args: OwnCommitMoved): Promise<void>;
	/** Listen to the stream's Domain revisions and own Commit lifecycle; returns dispose. */
	connect(): () => void;
	/** Operator accepted the stale notice: reseed prefill, swap in the newer bundle. */
	acceptStale(addr: TaskAddress): void;
	adoptInstance(instance: string, opts?: AdoptInstanceOptions): Promise<void>;
	/** Sync session when route props change (without soft-nav). */
	setScope(scope: BoardScope): void;
};

export function boardScopeKey(scope: BoardScope): string {
	if (scope.kind === 'boot') return `${scope.stream}||boot`;
	return `${scope.stream}|${scope.instance}|instance`;
}

export function timelineQueryForScope(scope: BoardScope): TimelineLoadQuery {
	if (scope.kind === 'boot') return { stream: scope.stream };
	return { stream: scope.stream, instance: scope.instance };
}

function streamOf(scope: BoardScope): string {
	return scope.stream;
}

function instanceOf(scope: BoardScope): string {
	return scope.kind === 'instance' ? scope.instance : '';
}

/**
 * Owns scope key, timeline load/reload, Domain-change projection refresh
 * (domainChanged / ownCommitMoved), cache beginScope, and Play→instance soft-nav.
 * OrgBoard paints from session.view / model; GUI must not invent play via /streams.
 */
export function createBoardSession(opts: BoardSessionOptions): BoardSession {
	let scope = $state.raw(opts.scope);
	let view = $state.raw<TimelineView | null>(null);
	let loading = $state(false);
	let error = $state('');
	let gen = 0;

	const { timeline, model, formCache, recapCache, navigateToInstance, hydrate, dropSeededDraft } =
		opts;

	let queue: { change: DomainChange; resolve: () => void }[] = [];
	let draining = false;

	const tracker = createDomainChangeTracker((revision) => {
		void domainChanged({ origin: 'foreign', revision });
	});

	function applyScopeToModel(next: BoardScope) {
		model.setScope(streamOf(next), instanceOf(next));
	}

	applyScopeToModel(opts.scope);

	async function fetchView(
		query: TimelineLoadQuery,
		mode: 'load' | 'reload',
		fetchOpts?: { background?: boolean }
	): Promise<void> {
		const myGen = ++gen;
		if (mode === 'load') {
			loading = true;
			error = '';
			const key = boardScopeKey(scope);
			formCache.beginScope(key);
			recapCache.beginScope(key);
		}
		applyScopeToModel(scope);

		try {
			const next = await timeline.load(query);
			if (myGen !== gen) return;
			view = next;
			model.setView(next);
			error = '';
			if (mode === 'load') {
				tracker.reset(next.revision ?? 0);
			} else {
				tracker.advance(next.revision ?? 0);
			}
			if (scope.kind === 'instance') {
				hydrate?.({
					stream: scope.stream,
					instance: scope.instance,
					...(fetchOpts?.background ? { background: true } : {})
				});
			}
		} catch (e: unknown) {
			if (myGen !== gen) return;
			if (mode === 'load') {
				view = null;
				model.setView(null);
				error = e instanceof Error ? e.message : String(e);
			} else {
				tracker.rearm(view?.revision ?? 0);
			}
		} finally {
			if (myGen === gen && mode === 'load') {
				loading = false;
			}
		}
	}

	async function executePlan(plan: BoardRefreshPlan): Promise<void> {
		const waves: Promise<void>[] = [];

		if (plan.formMode === 'remount') {
			waves.push(formCache.refreshAllAfterDomainCommit());
		} else if (plan.formMode === 'revalidate') {
			const exempt = new Set(plan.ownKeys);
			waves.push(
				formCache.revalidateAll({
					hold: (e) => model.isBodyOpen(e.address) && !exempt.has(e.key),
					onSwap: (a) => dropSeededDraft?.(a)
				})
			);
		}

		// Hard-fetch only when missing/error. Ready rows stay painted so stay
		// Commit → done-band does not wipe BoardManyRecap (height collapse flash).
		// Soft refresh of ready targets is handled by revalidateRecaps below.
		for (const addr of plan.recapRefresh) {
			const key = taskAddressKey(addr);
			const existing = recapCache.get(key);
			if (existing?.status === 'ready' || existing?.status === 'loading') {
				continue;
			}
			recapCache.invalidate(key);
			recapCache.enqueue([addr]);
		}
		if (plan.revalidateRecaps) {
			waves.push(recapCache.revalidateAll());
		}
		if (plan.timeline) {
			waves.push(
				fetchView(timelineQueryForScope(scope), 'reload', {
					background: plan.background
				})
			);
		} else if (plan.worklistOnly && scope.kind === 'instance') {
			hydrate?.({
				stream: scope.stream,
				instance: scope.instance,
				...(plan.background ? { background: true } : {})
			});
		}

		await Promise.all(waves);
	}

	function domainChanged(change: DomainChange): Promise<void> {
		if (change.origin === 'own') {
			tracker.noteOwn(change.revision);
		}
		return new Promise((resolve) => {
			queue.push({ change, resolve });
			if (!draining) {
				draining = true;
				setTimeout(() => void drain(), 0);
			}
		});
	}

	function ownCommitMoved(args: OwnCommitMoved): Promise<void> {
		return domainChanged({
			origin: 'own',
			revision: args.revision,
			addr: args.addr,
			follow: args.follow,
			submitMany: args.submitMany ?? false
		});
	}

	async function drain() {
		try {
			while (queue.length > 0) {
				const batch = queue;
				queue = [];
				try {
					await executePlan(
						planBoardRefresh(
							batch.map((b) => b.change),
							{
								scopeKind: scope.kind,
								hasView: view !== null
							}
						)
					);
				} finally {
					for (const b of batch) b.resolve();
				}
			}
		} finally {
			draining = false;
		}
	}

	return {
		get scope() {
			return scope;
		},
		get scopeKey() {
			return boardScopeKey(scope);
		},
		get view() {
			return view;
		},
		get loading() {
			return loading;
		},
		get error() {
			return error;
		},
		setScope(next: BoardScope) {
			scope = next;
			applyScopeToModel(next);
		},
		async load() {
			await fetchView(timelineQueryForScope(scope), 'load');
		},
		async reload() {
			await fetchView(timelineQueryForScope(scope), 'reload');
		},
		domainChanged,
		ownCommitMoved,
		connect() {
			if (!opts.events) return () => {};
			const unsubEvents = opts.events.subscribe(scope.stream, (r) => tracker.remote(r));
			const unsubCommits =
				opts.commits?.observeCommits({
					started: () => tracker.commitStarted(),
					settled: (r) => tracker.commitSettled(r)
				}) ?? (() => {});
			return () => {
				unsubEvents();
				unsubCommits();
			};
		},
		acceptStale(addr: TaskAddress) {
			dropSeededDraft?.(addr);
			formCache.acceptStale(taskAddressKey(addr));
		},
		async adoptInstance(instance: string, adoptOpts: AdoptInstanceOptions = {}) {
			if (adoptOpts.bundle && adoptOpts.bundleAddr) {
				formCache.putReady(adoptOpts.bundleAddr, adoptOpts.bundle);
			}
			const stream = streamOf(scope);
			scope = { kind: 'instance', stream, instance };
			applyScopeToModel(scope);
			await navigateToInstance({
				stream,
				instance,
				focus: adoptOpts.focus
			});
		}
	};
}

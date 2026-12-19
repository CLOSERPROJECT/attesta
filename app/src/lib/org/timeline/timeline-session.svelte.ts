import type { CommitOutcome } from '../commit-port.js';
import type { DomainEventsPort } from '../domain-events-port.js';
import type { TaskFormBundle } from '../form/task-form-bundle.js';
import type { CommitObserver } from '../session.svelte.js';
import { taskAddressKey, type TaskAddress } from '../task-address.js';
import { recapHasSubmissions } from '../task-recap-port.js';
import type { TimelineLoadQuery, TimelinePort } from './timeline-port.js';
import type { TimelineView } from './types.js';
import type { DomainChange, OwnDomainChange } from './timeline-refresh-plan.js';
import { planTimelineRefresh, type TimelineRefreshPlan } from './timeline-refresh-plan.js';
import type { TimelineFormCache } from './timeline-form-cache.svelte.js';
import type { TimelineRecapCache } from './timeline-recap-cache.svelte.js';
import type { TimelineModel } from './timeline-model.svelte.js';
import type { TimelineTaskFocus } from './timeline-url.js';
import { createDomainChangeTracker } from './domain-change-tracker.js';

/** Timeline route: Play boot, locked /preview blueprint, or minted stream instance. */
export type TimelineRoute =
	| { kind: 'boot'; stream: string }
	| { kind: 'preview'; stream: string }
	| { kind: 'instance'; stream: string; instance: string };

export type AdoptInstanceOptions = {
	focus?: TimelineTaskFocus | null;
	bundleAddr?: TaskAddress;
	bundle?: CommitOutcome['nextTaskFormBundle'] | TaskFormBundle | null;
};

export type NavigateToInstance = (args: {
	stream: string;
	instance: string;
	focus?: TimelineTaskFocus | null;
}) => Promise<void>;

export type TimelineSessionOptions = {
	route: TimelineRoute;
	timeline: TimelinePort;
	model: TimelineModel;
	formCache: TimelineFormCache;
	recapCache: TimelineRecapCache;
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

export type TimelineSession = {
	readonly route: TimelineRoute;
	readonly routeKey: string;
	view: TimelineView | null;
	loading: boolean;
	error: string;
	load(): Promise<void>;
	reload(): Promise<void>;
	/**
	 * The Domain changed (own Commit or foreign tip). Refreshes the projections
	 * planTimelineRefresh selects. Resolves when form remount/revalidate, recap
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
	setRoute(route: TimelineRoute): void;
};

export function timelineRouteKey(route: TimelineRoute): string {
	if (route.kind === 'preview') {
		return `${route.stream}||preview`;
	}
	if (route.kind === 'boot') {
		return `${route.stream}||boot`;
	}
	return `${route.stream}|${route.instance}|instance`;
}

export function timelineQueryForRoute(route: TimelineRoute): TimelineLoadQuery {
	if (route.kind === 'preview') {
		return { stream: route.stream, preview: true };
	}
	if (route.kind === 'boot') {
		return { stream: route.stream };
	}
	return { stream: route.stream, instance: route.instance };
}

function streamOf(route: TimelineRoute): string {
	return route.stream;
}

function instanceOf(route: TimelineRoute): string {
	return route.kind === 'instance' ? route.instance : '';
}

/**
 * Owns route key, timeline load/reload, Domain-change projection refresh
 * (domainChanged / ownCommitMoved), cache beginStream, and Play→instance soft-nav.
 * OrgTimeline paints from session.view / model; GUI must not invent play via /streams.
 */
export function createTimelineSession(opts: TimelineSessionOptions): TimelineSession {
	let route = $state.raw(opts.route);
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

	function applyRouteToModel(next: TimelineRoute) {
		model.setScope(streamOf(next), instanceOf(next));
	}

	applyRouteToModel(opts.route);

	async function fetchView(
		query: TimelineLoadQuery,
		mode: 'load' | 'reload',
		fetchOpts?: { background?: boolean; quietAppear?: boolean }
	): Promise<void> {
		const myGen = ++gen;
		if (mode === 'load') {
			loading = true;
			error = '';
			const key = timelineRouteKey(route);
			formCache.beginStream(key, {
				preview: route.kind === 'preview'
			});
			recapCache.beginStream(key);
		}
		applyRouteToModel(route);

		try {
			const next = await timeline.load(query);
			if (myGen !== gen) return;
			view = next;
			model.setView(next, { quietAppear: fetchOpts?.quietAppear });
			error = '';
			if (mode === 'load') {
				tracker.reset(next.revision ?? 0);
			} else {
				tracker.advance(next.revision ?? 0);
			}
			if (route.kind === 'instance') {
				hydrate?.({
					stream: route.stream,
					instance: route.instance,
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

	async function executePlan(plan: TimelineRefreshPlan): Promise<void> {
		const waves: Promise<void>[] = [];

		if (plan.formMode === 'remount') {
			waves.push(formCache.refreshAllAfterDomainCommit());
		} else if (plan.formMode === 'revalidate') {
			waves.push(
				formCache.revalidateAll({
					hold: () => false,
					onSwap: (a) => dropSeededDraft?.(a)
				})
			);
		}

		// Hard-fetch missing/error, and ready-empty (timeline preload of submitMany
		// N=0). Ready rows stay painted so stay Commit → done-band does not wipe
		// TimelineManyRecap. Soft refresh of ready-with-rows is revalidateRecaps below.
		for (const addr of plan.recapRefresh) {
			const key = taskAddressKey(addr);
			const existing = recapCache.get(key);
			if (existing?.status === 'loading') {
				continue;
			}
			if (existing?.status === 'ready' && existing.table && recapHasSubmissions(existing.table)) {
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
				fetchView(timelineQueryForRoute(route), 'reload', {
					background: plan.background,
					// Own stay/advance reloads (background=false) must not ring-flash
					// nest rows the operator just minted; foreign tips still flash.
					quietAppear: !plan.background
				})
			);
		} else if (plan.worklistOnly && route.kind === 'instance') {
			hydrate?.({
				stream: route.stream,
				instance: route.instance,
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
						planTimelineRefresh(
							batch.map((b) => b.change),
							{
								routeKind: route.kind,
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
		get route() {
			return route;
		},
		get routeKey() {
			return timelineRouteKey(route);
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
		setRoute(next: TimelineRoute) {
			route = next;
			applyRouteToModel(next);
		},
		async load() {
			await fetchView(timelineQueryForRoute(route), 'load');
		},
		async reload() {
			await fetchView(timelineQueryForRoute(route), 'reload');
		},
		domainChanged,
		ownCommitMoved,
		connect() {
			if (!opts.events) return () => {};
			const unsubEvents = opts.events.subscribe(route.stream, (r) => tracker.remote(r));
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
			const stream = streamOf(route);
			route = { kind: 'instance', stream, instance };
			applyRouteToModel(route);
			await navigateToInstance({
				stream,
				instance,
				focus: adoptOpts.focus
			});
		}
	};
}

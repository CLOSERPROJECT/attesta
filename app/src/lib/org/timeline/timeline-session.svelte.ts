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
import { formEntryKey, isHeldForm } from './timeline-form-cache.svelte.js';
import type {
	FormCacheRef,
	FormHold,
	TimelineFormCache,
	TimelineFormEntry
} from './timeline-form-cache.svelte.js';
import type { EmbedSeed } from './timeline-embed-open.svelte.js';
import { keepHeldCards, timelineCards } from './timeline-held-cards.js';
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

/** Operator Drafts behind the timeline's forms (OrgSession owns them, ADR-0009). */
export type TimelineDrafts = {
	edited(addr: TaskAddress, seed: EmbedSeed): boolean;
	/** Drops prefill nobody edited, so the form reopens on the newest one. */
	dropPrefill(addr: TaskAddress, seed: EmbedSeed): void;
	/** Drops what the operator typed too. */
	discard(addr: TaskAddress, seed: EmbedSeed): void;
	/** Drops what a refused Commit of this form said. */
	forgetRefusal(addr: TaskAddress, seed: EmbedSeed): void;
	/** Drops what a refused Commit made on another page said. */
	showPage(page: string): void;
};

export type TimelineSessionOptions = {
	route: TimelineRoute;
	timeline: TimelinePort;
	model: TimelineModel;
	formCache: TimelineFormCache;
	recapCache: TimelineRecapCache;
	navigateToInstance: NavigateToInstance;
	hydrate?: (args: { stream: string; instance: string; background?: boolean }) => void;
	drafts: TimelineDrafts;
	events?: DomainEventsPort;
	commits?: { observeCommits(observer: CommitObserver): () => void };
};

export type OwnCommitMoved = {
	addr: TaskAddress;
	seed?: EmbedSeed;
	landed?: TaskAddress;
	follow: OwnDomainChange['follow'];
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
	/**
	 * Operator asked for the newest data on a held form: what they typed goes once
	 * it is loaded. Settles when loaded or failed.
	 */
	acceptStale(addr: TaskAddress, seed?: EmbedSeed): Promise<void>;
	/** A held form that is no longer open takes the newest data; a Draft in it survives. */
	releaseClosedForms(): void;
	/** The operator cleared the form: it reopens on the newest data at hand. */
	formDiscarded(addr: TaskAddress, seed?: EmbedSeed): void;
	/** A Commit was made here; `instance` is the Stream instance it wrote to. */
	ownCommit(made: { instance: string; revision: number }): void;
	/** The work shown is ended and it was the last Commit made here that ended it. */
	readonly endedByOwnCommit: boolean;
	/** Bundle a Commit returned for the next Task; held when that form is open with edits. */
	putNextForm(addr: TaskAddress, bundle: TaskFormBundle): void;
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
	/** Last loaded view; `view` differs while a held form keeps its card's address. */
	let loaded: TimelineView | null = null;
	/** The last Commit made here, until the timeline shows what it did. */
	let own = $state.raw<{ instance: string; revision: number } | null>(null);

	const { timeline, model, formCache, recapCache, navigateToInstance, hydrate, drafts } = opts;

	let queue: { change: DomainChange; resolve: () => void }[] = [];
	let draining = false;

	const tracker = createDomainChangeTracker((revision) => {
		void domainChanged({ origin: 'foreign', revision });
	});

	function applyRouteToModel(next: TimelineRoute) {
		model.setScope(streamOf(next), instanceOf(next));
	}

	applyRouteToModel(opts.route);

	// Shows the Commit and no end: a later end is someone else's.
	function settleOwnCommit() {
		if (!own || view?.instance !== own.instance || view.outcome) return;
		if ((view.revision ?? 0) >= own.revision) own = null;
	}

	/** A form still held could not load the newest data, so what was refused is still there. */
	function forgetRefusalOnceReplaced(key: string, addr: TaskAddress, seed: EmbedSeed) {
		if (!isHeldForm(formCache.get(key))) drafts.forgetRefusal(addr, seed);
	}

	const openAndHeld: FormHold = (entry) =>
		isHeldForm(entry) && model.isBodyOpen(entry.address, entry.seed);

	const editedAndOpen: FormHold = ({ address, seed }) =>
		model.isBodyOpen(address, seed) && drafts.edited(address, seed);

	const dropPrefill = ({ address, seed }: FormCacheRef) => drafts.dropPrefill(address, seed);

	/**
	 * Which mounted forms a refresh leaves alone. A form that was only a locked
	 * preview when the refresh began has nothing to protect.
	 */
	function holdFor(plan: TimelineRefreshPlan): FormHold {
		const { ownKeys, landedKeys, holdOpenForms } = plan;
		const locked = (view ? timelineCards(view) : [])
			.filter((card) => !card.sub.orgActionable)
			.map((card) => card.key);
		return (entry) => {
			if (ownKeys.includes(entry.key)) return false;
			if (editedAndOpen(entry)) return true;
			if (!holdOpenForms || landedKeys.includes(entry.key)) return false;
			return (
				model.isBodyOpen(entry.address, entry.seed) &&
				(isHeldForm(entry) || !locked.includes(entry.key))
			);
		};
	}

	function paint(next: TimelineView, hold: FormHold, quietAppear?: boolean) {
		const held = Object.values(formCache.entries)
			.filter((entry) => entry.status === 'ready' && hold(entry))
			.map((entry) => entry.key);
		loaded = next;
		view = keepHeldCards(view, next, held);
		model.setView(view, { quietAppear });
		settleOwnCommit();
		if (held.length === 0) return;
		for (const { key, sub } of timelineCards(view)) {
			if (key !== null && held.includes(key)) {
				formCache.setSubmittable(key, sub.orgActionable === true);
			}
		}
	}

	async function fetchView(
		query: TimelineLoadQuery,
		mode: 'load' | 'reload',
		fetchOpts?: { background?: boolean; quietAppear?: boolean; hold?: FormHold }
	): Promise<TimelineView | undefined> {
		const myGen = ++gen;
		if (mode === 'load') {
			loading = true;
			error = '';
			const key = timelineRouteKey(route);
			drafts.showPage(key);
			formCache.beginStream(key, {
				preview: route.kind === 'preview'
			});
			recapCache.beginStream(key);
		}
		applyRouteToModel(route);

		try {
			const next = await timeline.load(query);
			// Superseded: not painted, but still what a refresh waiting on it learned.
			if (myGen !== gen) return next;
			paint(next, fetchOpts?.hold ?? openAndHeld, fetchOpts?.quietAppear);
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
			return next;
		} catch (e: unknown) {
			if (myGen !== gen) return;
			if (mode === 'load') {
				view = null;
				loaded = null;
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

	/** Which forms the server still serves: it refuses the others, so they are not asked for. */
	function servedBy(next: TimelineView): (entry: TimelineFormEntry) => boolean {
		const served = timelineCards(next)
			.filter(({ sub }) => sub.formServed)
			.map((card) => card.key);
		const orphan = model.orphanFocus;
		const orphanKey = orphan && !orphan.provisionalJob ? formEntryKey(orphan) : null;
		return (entry) => served.includes(entry.key) || entry.key === orphanKey;
	}

	async function executePlan(plan: TimelineRefreshPlan): Promise<void> {
		const waves: Promise<void>[] = [];
		const hold = holdFor(plan);

		if (plan.forms) {
			for (const entry of Object.values(formCache.entries)) {
				if (isHeldForm(entry) && !hold(entry)) formCache.clearHold(entry.key);
			}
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
		let reload: Promise<TimelineView | undefined> = Promise.resolve(undefined);
		if (plan.timeline) {
			reload = fetchView(timelineQueryForRoute(route), 'reload', {
				background: plan.background,
				// Own stay/advance reloads (background=false) must not ring-flash
				// nest rows the operator just minted; foreign tips still flash.
				quietAppear: !plan.background,
				hold
			});
			waves.push(reload.then(() => {}));
		} else if (plan.worklistOnly && route.kind === 'instance') {
			hydrate?.({
				stream: route.stream,
				instance: route.instance,
				...(plan.background ? { background: true } : {})
			});
		}

		if (plan.forms) {
			// Only the reloaded timeline says which forms the server still serves.
			waves.push(
				reload.then((next) =>
					formCache.revalidateAll({
						hold,
						onSwap: dropPrefill,
						spent: plan.ownKeys,
						served: next ? servedBy(next) : undefined
					})
				)
			);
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
			seed: args.seed,
			landed: args.landed,
			follow: args.follow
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
					settled: (r) => tracker.commitSettled(r),
					outOfDate: () =>
						void domainChanged({ origin: 'foreign', revision: tracker.known ?? 0, refused: true })
				}) ?? (() => {});
			return () => {
				unsubEvents();
				unsubCommits();
			};
		},
		async acceptStale(addr: TaskAddress, seed: EmbedSeed = {}) {
			const key = formEntryKey(addr, seed);
			await formCache.acceptStale(key, {
				onSwap: () => {
					const place = view && timelineCards(view).find((card) => card.key === key)?.place;
					drafts.discard(addr, seed);
					if (!loaded) return;
					paint(loaded, openAndHeld);
					const card = timelineCards(loaded).find((c) => c.place === place);
					// The card went back to the address the server gave it: keep the operator on it.
					if (!card?.ref || card.key === key) return;
					model.setBodyOpen(addr, false, seed);
					model.select(card.ref.address, card.ref.seed);
				}
			});
			forgetRefusalOnceReplaced(key, addr, seed);
		},
		releaseClosedForms() {
			const closed = Object.values(formCache.entries).filter(
				(e) => isHeldForm(e) && !model.isBodyOpen(e.address, e.seed)
			);
			if (closed.length === 0) return;
			for (const { key, address, seed } of closed) {
				void formCache
					.acceptStale(key, {
						// It may be open again by the time the data arrives.
						hold: (entry) => model.isBodyOpen(entry.address, entry.seed),
						onSwap: dropPrefill
					})
					.then(() => forgetRefusalOnceReplaced(key, address, seed));
			}
			if (loaded) paint(loaded, openAndHeld);
		},
		formDiscarded(addr: TaskAddress, seed: EmbedSeed = {}) {
			formCache.beginFreshDraft(addr, seed);
			drafts.forgetRefusal(addr, seed);
		},
		ownCommit(made) {
			own = made;
			settleOwnCommit();
		},
		get endedByOwnCommit() {
			return own !== null && own.instance === view?.instance;
		},
		putNextForm(addr: TaskAddress, bundle: TaskFormBundle) {
			formCache.offerReady(addr, bundle, { hold: editedAndOpen, onSwap: dropPrefill });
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

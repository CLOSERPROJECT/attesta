<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { searchParams } from 'sv-router';

	import * as m from '#lib/paraglide/messages.js';

	import type { CommitOutcome } from '../commit-port.js';
	import {
		applyCommitFollowThrough,
		decideCommitFollowThrough,
		isSameTaskMintAdopt
	} from '../commit-follow-through.js';
	import { orgSession } from '../org-app.svelte.js';
	import { createSseDomainEventsPort } from '../sse-domain-events-port.js';
	import { fetchStreamTitle } from '../stream-meta.js';
	import { normalizeTaskAddress, taskAddressKey, type TaskAddress } from '../task-address.js';
	import { createHttpTimelinePort } from './http-timeline-port.js';
	import { pageChromeAttrs } from './timeline-chrome.js';
	import TimelineStep from './timeline-step.svelte';
	import EndedNotice from './ended-notice.svelte';
	import { navigateOrgTarget, orgMyStreamDashboardPath } from '../../router/navigate-target.js';
	import { navigate } from '../../router/index.js';
	import ArrowLeft from '@lucide/svelte/icons/arrow-left';
	import ArrowUpRight from '@lucide/svelte/icons/arrow-up-right';
	import ChevronsDownUpIcon from '@lucide/svelte/icons/chevrons-down-up';
	import { Button, buttonVariants } from '#lib/shadcn/ui/button/index.js';
	import { Checkbox } from '#lib/shadcn/ui/checkbox/index.js';
	import * as Collapsible from '#lib/shadcn/ui/collapsible/index.js';
	import { Label } from '#lib/shadcn/ui/label/index.js';
	import { cn } from '#lib/shadcn/utils.js';
	import { setTimelineEmbed, type TimelineEmbedApi } from './timeline-context.js';
	import { createTimelineSession, type TimelineRoute } from './timeline-session.svelte.js';
	import {
		TimelineModel,
		formRefsFromTimeline,
		recapAddressesFromTimeline,
		setTimelineModel
	} from './timeline-model.svelte.js';
	import { refusalText } from '../refusal-text.js';
	import { timelineCards } from './timeline-held-cards.js';
	import { timelineRoleBadgeLabel } from './timeline-role-badge-label.js';
	import { timelineFormCache, type TimelineFormEntry } from './timeline-form-cache.svelte.js';
	import { timelineRecapCache } from './timeline-recap-cache.svelte.js';
	import {
		TimelineNestCollapse,
		setTimelineNestCollapse
	} from './timeline-nest-collapse.svelte.js';
	import { bootPreviewPresentation } from './boot-preview-presentation.js';
	import {
		GUEST_COMPACT_PAGE_PAD,
		GUEST_TIMELINE_BOTTOM_SPACER
	} from '../../preview-embed-canvas.js';
	import EmbeddedTaskPanel from './embedded-task-panel.svelte';
	import { scrollFormIntoView } from './scroll-form-into-view.js';
	import { SCOPE_SEARCH_KEY } from '../scope-options.js';
	import { stayAftermath } from './commit-stay-recap.js';
	import { takeScanFocus } from './take-scan-focus.js';
	import {
		addressFromTimelineTask,
		TIMELINE_TASK_SEARCH_KEY,
		timelineTaskFromAddress,
		encodeTimelineTaskParam,
		parseTimelineTaskParam,
		type TimelineTaskFocus
	} from './timeline-url.js';
	import { resolveTaskDeepLink } from '../worklist-nav.js';
	import { createHttpPassportsPort } from '../passports/http-passports-port.js';
	import { chainRows } from '../passports/passport-chain-rows.js';
	import type { InstancePassport } from '../passports/types.js';
	import { formatSubmissionTimestamp } from '../submission-table.js';

	import './org-timeline.css';
	import './role-pill.css';

	type Props = {
		route: TimelineRoute;
		/** Preview iframe host: fire once timeline has data (or error) enough to paint. */
		onPaintReady?: () => void | Promise<void>;
	};

	let { route, onPaintReady }: Props = $props();

	const nestCollapse = new TimelineNestCollapse();
	setTimelineNestCollapse(nestCollapse);

	function syncFocusToUrl(next: TimelineTaskFocus | null) {
		if (next) {
			searchParams.set(TIMELINE_TASK_SEARCH_KEY, encodeTimelineTaskParam(next), {
				replace: true
			});
		} else if (searchParams.get(TIMELINE_TASK_SEARCH_KEY) != null) {
			searchParams.delete(TIMELINE_TASK_SEARCH_KEY, undefined, { replace: true });
		}
	}

	const model = new TimelineModel({ syncUrl: syncFocusToUrl });
	setTimelineModel(model);

	const timelinePort = createHttpTimelinePort();
	const passportsPort = createHttpPassportsPort();

	const session = createTimelineSession({
		// One-shot init; `$effect` below keeps route in sync with route props.
		route: untrack(() => route),
		timeline: timelinePort,
		events: createSseDomainEventsPort(),
		commits: orgSession,
		model,
		formCache: timelineFormCache,
		recapCache: timelineRecapCache,
		navigateToInstance: async ({ stream: s, instance: i, focus }) => {
			const scopeKey = searchParams.get(SCOPE_SEARCH_KEY);
			const search = {
				...(focus != null ? { [TIMELINE_TASK_SEARCH_KEY]: encodeTimelineTaskParam(focus) } : {}),
				...(scopeKey != null ? { [SCOPE_SEARCH_KEY]: String(scopeKey) } : {})
			};
			await navigate('/:stream/i/:instance', {
				params: { stream: s, instance: i },
				search,
				replace: true
			});
		},
		hydrate: (args) => {
			void orgSession.hydrate(
				{ stream: args.stream, instance: args.instance },
				{ keepOnError: args.background === true }
			);
		},
		drafts: {
			edited: (addr, seed) => {
				const d = orgSession.draftAddress(addr, seed);
				return orgSession.hasDirtyDraft(d.taskPath, d.draftBagInstanceKey);
			},
			dropPrefill: (addr, seed) => {
				const d = orgSession.draftAddress(addr, seed);
				orgSession.dropSeededDraft(d.taskPath, d.draftBagInstanceKey);
			},
			discard: (addr, seed) => {
				const d = orgSession.draftAddress(addr, seed);
				orgSession.clearDraft(d.taskPath, d.draftBagInstanceKey);
			}
		}
	});

	const view = $derived(session.view);
	const commitError = $derived.by(() => {
		const refused = orgSession.commitRefusal;
		if (!refused) return orgSession.commitError;
		const badges = [
			...(orgSession.result?.roleBadges ?? []),
			...(view ? timelineCards(view).flatMap((card) => card.sub.roleBadges ?? []) : [])
		];
		const names = new Map(badges.map((badge) => [badge.id, timelineRoleBadgeLabel(badge)]));
		return refusalText(refused.code, refused.details, (slug) => names.get(slug) ?? slug);
	});
	const error = $derived(session.error);
	const loading = $derived(session.loading);
	const stream = $derived(route.stream);
	const instance = $derived(route.kind === 'instance' ? route.instance : '');
	const isBoot = $derived(route.kind === 'boot' || route.kind === 'preview');
	const presentation = $derived(bootPreviewPresentation(route.kind));
	let streamTitle = $state('');
	let shellPainted = $state(false);
	/** After a deep-link gate deny, do not auto-focus first actionable. */
	let suppressAutoFocus = $state(false);

	/** Stay Commit → land on once-recap / many-recap (keyed by address). */
	let confirmRecapByKey = $state.raw<Record<string, true>>({});

	/** Deferred Passports aside — filled after instance timeline view loads. */
	let passports = $state.raw<InstancePassport[]>([]);
	let passportsLoadedRouteKey = '';
	let passportsAsideOpen = $state(true);
	/** Active streams: aside stays hidden until the DPP chrome button toggles it on. */
	let passportsUserRevealed = $state(false);

	const routeKey = $derived(session.routeKey);

	const focusFromUrl = $derived.by(() => {
		const raw = searchParams.get(TIMELINE_TASK_SEARCH_KEY);
		return parseTimelineTaskParam(raw == null ? null : String(raw));
	});

	const dashboardHref = $derived(orgMyStreamDashboardPath(stream));
	const cacheEntries = $derived(timelineFormCache.entries);

	const focusedAddress = $derived(
		model.selection ? addressFromTimelineTask(stream, instance, model.selection) : null
	);

	const orphanFocus = $derived(model.orphanFocus);
	const showAll = $derived(model.presentation.projectAll);
	const actionableOnlyEmpty = $derived(model.isEmpty);
	/** Page attrs: any open body vs act-now-open fade gate. */
	const substepBodyOpen = $derived(model.hasOpenSubstepBody);
	const pageChrome = $derived(pageChromeAttrs({ actNowOpen: model.actNowOpen.pageActNowOpen }));
	const passportsAsideVisible = $derived(
		passports.length > 0 && (model.presentation.passportsAsideAutoVisible || passportsUserRevealed)
	);
	const dppRevealButtonVisible = $derived(
		passports.length > 0 && !!model.view && model.presentation.dppRevealButtonVisible
	);

	function togglePassportsAside() {
		if (passportsUserRevealed) {
			passportsUserRevealed = false;
			return;
		}
		passportsUserRevealed = true;
		passportsAsideOpen = true;
	}

	function setFocus(addr: TaskAddress) {
		const prev = focusedAddress;
		if (prev && taskAddressKey(prev) !== taskAddressKey(addr)) {
			clearConfirmRecap(prev);
		}
		model.select(addr);
		const el = document.querySelector(`[data-address-key="${CSS.escape(taskAddressKey(addr))}"]`);
		el?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
	}

	function clearFocus() {
		clearConfirmRecap();
		model.clearSelection();
	}

	function collapseAllNests() {
		nestCollapse.collapseAll();
		model.collapseAllBodies();
	}

	function getEntry(addr: TaskAddress): TimelineFormEntry | undefined {
		void cacheEntries;
		return timelineFormCache.get(taskAddressKey(addr));
	}

	function confirmRecapFor(addr: TaskAddress): boolean {
		return confirmRecapByKey[taskAddressKey(addr)] === true;
	}

	function markConfirmRecap(addr: TaskAddress) {
		const key = taskAddressKey(addr);
		if (key in confirmRecapByKey) return;
		confirmRecapByKey = { ...confirmRecapByKey, [key]: true };
	}

	function clearConfirmRecap(addr?: TaskAddress) {
		if (!addr) {
			if (Object.keys(confirmRecapByKey).length === 0) return;
			confirmRecapByKey = {};
			return;
		}
		const key = taskAddressKey(addr);
		if (!(key in confirmRecapByKey)) return;
		const next = { ...confirmRecapByKey };
		delete next[key];
		confirmRecapByKey = next;
	}

	function pinAfterCommit(addr: TaskAddress, outcome: CommitOutcome) {
		model.pinJustCompleted(addr, outcome.submissionId);
	}

	const acceptStale: TimelineEmbedApi['acceptStale'] = async (addr, seed) => {
		await session.acceptStale(addr, seed);
		orgSession.clearCommitRefusal();
	};

	/** The last Commit made here, until the timeline shows what it did. */
	let ownCommit = $state.raw<{ instance: string; revision: number } | null>(null);
	$effect(() => {
		if (!ownCommit || view?.instance !== ownCommit.instance || view.outcome) return;
		// Shows this Commit and no end: a later end is someone else's.
		if ((view.revision ?? 0) >= ownCommit.revision) ownCommit = null;
	});

	const onCommitted: TimelineEmbedApi['onCommitted'] = (addr, outcome, opts) => {
		// A Job instance of the anchor Job is the Stream instance, the one that can end.
		ownCommit = { instance: outcome.jobInstanceId, revision: outcome.revision ?? 0 };
		const decision = decideCommitFollowThrough(outcome, addr);
		pinAfterCommit(addr, outcome);
		const revision = outcome.revision ?? null;
		function notifyOwnMoved(follow: 'stay' | 'leaving' | 'advance', landed?: TaskAddress) {
			void session.ownCommitMoved({ addr, seed: opts?.seed, landed, follow, revision });
		}
		if (decision.kind === 'stay') {
			const aftermath = stayAftermath(Boolean(opts?.submitMany));
			if (aftermath.clearUnderFormLinks) {
				orgSession.clearLinksStay();
			}
			notifyOwnMoved('stay');
			markConfirmRecap(addr);
			return;
		}

		clearConfirmRecap(addr);
		const target = decision.target;

		if (target.kind === 'task') {
			const nextAddr = normalizeTaskAddress(target);
			if (outcome.nextTaskFormBundle) {
				session.putNextForm(nextAddr, outcome.nextTaskFormBundle);
			}
			if (session.route.kind === 'boot' && target.instance) {
				notifyOwnMoved('leaving');
				void session.adoptInstance(target.instance, {
					focus: timelineTaskFromAddress(nextAddr),
					bundleAddr: nextAddr,
					bundle: outcome.nextTaskFormBundle
				});
				return;
			}
			// startingNew+stay: adopt minted same-Task address, then park as stay
			// (soft remount / many-recap) — do not advance-navigate or hard remount.
			if (isSameTaskMintAdopt(addr, target)) {
				const aftermath = stayAftermath(Boolean(opts?.submitMany));
				if (aftermath.clearUnderFormLinks) {
					orgSession.clearLinksStay();
				}
				setFocus(nextAddr);
				notifyOwnMoved('stay', nextAddr);
				markConfirmRecap(nextAddr);
				return;
			}
			applyCommitFollowThrough(decision, {
				clearLinksStay: () => orgSession.clearLinksStay(),
				navigate: (t) => {
					if (t.kind === 'task') {
						setFocus(normalizeTaskAddress(t));
						notifyOwnMoved('advance');
						return;
					}
					notifyOwnMoved('leaving');
					navigateOrgTarget(t);
				}
			});
			return;
		}

		if (target.kind === 'home') {
			if (session.route.kind === 'boot') {
				notifyOwnMoved('leaving');
				void session.adoptInstance(target.instance, { focus: null });
				orgSession.clearLinksStay();
				return;
			}
			clearFocus();
			orgSession.clearLinksStay();
			notifyOwnMoved('advance');
			return;
		}

		notifyOwnMoved('leaving');
		applyCommitFollowThrough(decision, {
			clearLinksStay: () => orgSession.clearLinksStay(),
			navigate: navigateOrgTarget
		});
	};

	const timelineApi: TimelineEmbedApi = {
		getEntry,
		get focus() {
			return model.selection;
		},
		isFocused(addr) {
			return model.isSelected(addr);
		},
		setFocus,
		isEmbedOpen(addr) {
			return model.isBodyOpen(addr);
		},
		setEmbedOpen(addr, open) {
			model.setBodyOpen(addr, open);
		},
		toggleEmbedOpen(addr) {
			return model.toggleBody(addr);
		},
		confirmRecapFor,
		onCommitted,
		acceptStale,
		get presentation() {
			return presentation;
		}
	};
	setTimelineEmbed(timelineApi);

	$effect(() => {
		if (!presentation.forceShowAll) return;
		model.setShowAll(true);
	});

	// Stream dialog iframe: signal paint-ready after load settles (view or error), not DOMContentLoaded.
	$effect(() => {
		if (!presentation.active || !onPaintReady) return;
		if (loading) return;
		if (!view && !error) return;
		void onPaintReady();
	});

	onMount(() => {
		shellPainted = true;
		void fetchStreamTitle(stream).then((title) => {
			streamTitle = title;
		});
		// Do not dispose the process-wide cache on unmount — Play→instance soft-nav
		// remounts the timeline and must keep putReady / in-flight preload entries.
	});

	// Load via TimelineSession (boot = { stream }; instance = { stream, instance }).
	$effect(() => {
		session.setRoute(route);
		void session.load();
	});

	$effect(() => {
		void model.openBodies;
		untrack(() => session.releaseClosedForms());
	});

	// One events subscription per stream; instance changes keep it (Domain is per stream).
	$effect(() => {
		void stream;
		return untrack(() => session.connect());
	});

	// URL → selection (opens body only when focus changes — see setFocusFromUrl).
	$effect(() => {
		const fromUrl = focusFromUrl;
		if (fromUrl) {
			model.setFocusFromUrl(fromUrl);
		}
	});

	$effect(() => {
		void orgSession.scanFocus;
		const s = stream;
		const i = instance;
		untrack(() => takeScanFocus(orgSession, model, s, i));
	});

	// Orphan chrome: open once when the orphan address appears (not on every re-run).
	$effect(() => {
		const orphan = model.orphanFocus;
		if (!orphan) return;
		const key = taskAddressKey(orphan);
		untrack(() => {
			if (!model.isBodyOpen(orphan)) model.setBodyOpen(orphan, true);
		});
		void key;
	});

	// After shell paint: preload forms + recaps; auto-focus when sole actionable (Play only).
	$effect(() => {
		if (!shellPainted || loading) return;
		void routeKey;
		void isBoot;
		void presentation;
		void model.presentation.projectAll;
		void model.view;
		void model.selection;

		const addrs: TaskAddress[] = presentation.formPreloadAddresses({
			visibleSteps: model.visibleSteps,
			actionableAddresses: model.actionableAddresses
		});
		if (model.selection) {
			addrs.push(addressFromTimelineTask(stream, instance, model.selection));
		}
		const seededRefs =
			view && !isBoot
				? formRefsFromTimeline(view, {
						isBodyOpen: (addr, seed) => model.isBodyOpen(addr, seed),
						orphan: model.orphanFocus
					})
				: addrs.map((a) => ({ address: a, seed: {} }));
		// untrack: enqueue reads $state entries; without it, #setEntry re-fires this effect.
		untrack(() => {
			timelineFormCache.enqueueSeeded(seededRefs);
			// task-recap requires stream instance; boot Play has none.
			if (view && !isBoot) {
				timelineRecapCache.enqueue(recapAddressesFromTimeline(view));
			}
		});

		if (
			!presentation.skipSoleActionableAutofocus &&
			!focusFromUrl &&
			!model.selection &&
			!suppressAutoFocus
		) {
			model.applyLoadPolicy();
		}
	});

	// Deep-link gate once Worklist is available (unauthorized / unknown → clear focus).
	$effect(() => {
		const worklist = orgSession.result?.worklist;
		const addr = focusedAddress;
		if (!worklist || !addr || isBoot) return;
		const gate = resolveTaskDeepLink(
			addr.stream,
			addr.instance,
			addr.jobId,
			addr.jobInstanceId,
			addr.taskId,
			addr.provisionalJob,
			worklist
		);
		if (gate.kind === 'task') return;
		suppressAutoFocus = true;
		clearFocus();
		if (gate.kind !== 'home' || gate.instance !== instance) {
			navigateOrgTarget(gate);
		}
	});

	// Deferred Passports: after instance timeline view loads; ignore stale on route change.
	$effect(() => {
		const v = view;
		const sk = routeKey;
		const s = stream;
		const inst = instance;
		const instanceRoute = route.kind === 'instance';

		if (!instanceRoute || !v || !inst) {
			passports = [];
			passportsLoadedRouteKey = '';
			passportsUserRevealed = false;
			return;
		}

		if (sk !== passportsLoadedRouteKey) {
			passports = [];
			passportsLoadedRouteKey = sk;
			passportsUserRevealed = false;
		}

		let cancelled = false;
		void passportsPort.load({ stream: s, instance: inst }).then(
			(result) => {
				if (cancelled) return;
				passports = result.passports;
			},
			() => {
				if (cancelled) return;
				passports = [];
			}
		);

		return () => {
			cancelled = true;
		};
	});

	const chrome = $derived(presentation.chrome);
</script>

<div
	class={[
		'org-timeline-page process-page mx-auto flex min-h-0 w-full max-w-7xl min-w-0 flex-auto flex-col bg-[var(--org-elev-0)]',
		chrome.compactPagePad ? GUEST_COMPACT_PAGE_PAD : 'px-0 py-3 sm:p-3'
	]}
	data-testid="org-timeline"
	data-org-board="1"
	data-board-route={route.kind}
	data-board-preview={chrome.markBoardPreview ? '1' : undefined}
	data-show-all={showAll ? '1' : '0'}
	data-stream-status={view?.status ?? ''}
	data-substep-open={substepBodyOpen ? 'true' : 'false'}
	{...pageChrome}
	data-route-key={routeKey}
>
	<div
		class={[
			'org-timeline-toolbar mb-3 flex items-center justify-between gap-3 max-sm:flex-wrap max-sm:gap-y-2',
			chrome.toolbarContentInset && 'px-4 sm:px-0',
			chrome.stickyToolbar && 'sticky top-0 z-20 bg-[var(--org-elev-0)]'
		]}
		data-testid="board-chrome"
	>
		<header class="org-timeline-header flex min-w-0 flex-1 items-center gap-2 max-sm:min-w-0">
			{#if chrome.showBack}
				<Button
					href={dashboardHref}
					variant="outline"
					size="icon"
					class="shrink-0"
					aria-label={m.nav_back()}
					data-testid="board-chrome-back"
					data-sveltekit-reload
					rel="external"
					target="_self"
				>
					<ArrowLeft class="size-4" />
				</Button>
			{/if}
			<span class="timeline-header-line flex min-w-0 flex-[0_1_auto] flex-col gap-0">
				{#if chrome.showStreamEyebrow}
					<span
						class="timeline-header-index min-w-0 truncate text-xs text-secondary-foreground"
						data-testid="board-chrome-stream"
					>
						{streamTitle || stream}
					</span>
				{/if}
				{#if route.kind === 'instance'}
					<span
						class="timeline-header-title min-w-0 text-sm font-semibold text-foreground"
						data-testid="board-chrome-label"
					>
						{view?.label || instance}
					</span>
				{/if}
			</span>
			{#if model.presentation.instanceStatusChip}
				<span class="timeline-header-trail mr-0 shrink-0">
					<span
						class="status"
						data-status={model.ended ? 'ended' : 'completed'}
						data-testid="board-chrome-status"
						aria-label={model.ended ? m.stream_status_ended() : m.stream_status_done()}
					>
						{model.ended ? m.stream_status_ended() : m.stream_status_done()}
					</span>
				</span>
			{/if}
		</header>
		{#if view}
			<div
				class="stream-show-all-filter flex shrink-0 items-center justify-end gap-2 max-sm:w-full max-sm:flex-1 max-sm:basis-full max-sm:justify-end"
			>
				{#if model.view && model.presentation.showAllFilterVisible && chrome.allowShowAllFilter}
					<Label class={cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'cursor-pointer')}>
						<Checkbox
							class="js-show-all-filter border-foreground/35 bg-background shadow-none"
							checked={model.showAll}
							onCheckedChange={(v) => model.setShowAll(v === true)}
							data-testid="show-all-filter"
						/>
						{m.show_all()}
					</Label>
				{/if}
				{#if dppRevealButtonVisible}
					<Button
						type="button"
						variant="outline"
						size="sm"
						data-testid="org-board-dpp-reveal"
						aria-expanded={passportsAsideVisible}
						aria-pressed={passportsAsideVisible}
						onclick={togglePassportsAside}
					>
						{m.org_board_dpp_button({ count: passports.length })}
					</Button>
				{/if}
				<Button
					type="button"
					variant="outline"
					size="sm"
					data-testid="collapse-all"
					onclick={collapseAllNests}
				>
					<ChevronsDownUpIcon data-icon="inline-start" />
					{m.collapse_all()}
				</Button>
			</div>
		{/if}
	</div>

	<EndedNotice
		outcome={view?.outcome}
		reveal={ownCommit !== null && ownCommit.instance === view?.instance}
		class={chrome.toolbarContentInset ? 'mx-4 sm:mx-0' : undefined}
	/>

	{#if commitError}
		<!-- It stands far above the button that was pressed, off a phone's screen. -->
		<p
			class="text-sm text-destructive"
			data-testid="org-commit-error"
			role="alert"
			{@attach (el) => scrollFormIntoView(el)}
		>
			{commitError}
		</p>
	{/if}

	{#if loading && !view}
		<p class="text-sm text-zinc-500" data-testid="org-timeline-status">
			{m.loading()}
		</p>
	{:else if error && !view}
		<p class="text-sm text-destructive" data-testid="org-timeline-error" role="alert">
			{error}
		</p>
	{:else}
		<div class="org-board-main-grid grid min-w-0 grid-cols-1 items-start gap-4">
			<div class="org-board-timeline-col min-w-0">
				{#if orphanFocus}
					<section class="mb-6" data-testid="orphan-focus-embed">
						<EmbeddedTaskPanel
							address={orphanFocus}
							entry={getEntry(orphanFocus)}
							focused={true}
							confirmRecap={confirmRecapFor(orphanFocus)}
							open={model.isBodyOpen(orphanFocus)}
							onOpenChange={(next) => model.setBodyOpen(orphanFocus, next)}
							onFocus={() => setFocus(orphanFocus)}
							onCommitted={(outcome) => onCommitted(orphanFocus, outcome)}
							onAcceptStale={() => acceptStale(orphanFocus)}
						/>
					</section>
				{/if}

				{#if view}
					<div class="process-stream-block flex min-w-0 flex-col">
						<div class="js-show-all-filter-root stream-show-all-filter-root">
							{#if actionableOnlyEmpty}
								<div
									class="stream-show-all-filter-empty flex flex-col items-center justify-center rounded-lg border border-dashed border-border bg-muted/60 p-4 text-center text-muted-foreground"
								>
									<p class="m-0 text-xs leading-5 font-medium text-muted-foreground">
										No matching tasks
									</p>
									<p class="m-0 text-xs leading-4 text-muted-foreground">
										Turn on Show all to see the full stream timeline.
									</p>
								</div>
							{:else}
								<div
									class={[
										'stream-timeline-list grid min-w-0 gap-(--org-gap-step)',
										chrome.timelineBottomSpacer && GUEST_TIMELINE_BOTTOM_SPACER
									]}
								>
									{#each model.visibleSteps as vs (vs.step.stepId)}
										<TimelineStep projected={vs} {stream} {instance} />
									{/each}
								</div>
							{/if}
						</div>
					</div>
				{/if}
			</div>

			{#if passportsAsideVisible}
				<aside
					class="org-board-passports-aside order-[-1] min-w-0 rounded-lg border border-border bg-[var(--org-elev-3)] p-3 sm:sticky sm:top-4 sm:order-0"
					data-testid="org-board-passports"
				>
					<Collapsible.Root bind:open={passportsAsideOpen}>
						<Collapsible.Trigger
							class="org-board-passports-trigger flex min-h-0 w-full items-center gap-2 rounded-none p-0 hover:no-underline"
						>
							<h2 class="m-0 text-sm font-medium">{m.org_board_passports_heading()}</h2>
						</Collapsible.Trigger>
						<Collapsible.Content>
							<ul class="org-board-passports-list m-0 flex list-none flex-col gap-3 p-0">
								{#each passports as passport (passport.subjectId)}
									<li class="org-board-passports-item flex min-w-0 flex-col items-start gap-0.5">
										<span class="text-sm">{passport.label}</span>
										{#if passport.issuedAt}
											<span class="text-xs text-muted-foreground">
												{formatSubmissionTimestamp(passport.issuedAt)}
											</span>
										{/if}
										<Button
											href={passport.digitalLink}
											variant="link"
											class="h-auto gap-1 px-0 underline"
											target="_blank"
											rel="noopener noreferrer"
											data-testid="org-board-passport-link"
										>
											{m.org_board_passport_open()}
											<ArrowUpRight class="size-3.5" aria-hidden="true" />
										</Button>
										{#each [{ heading: m.org_board_passport_inputs(), links: passport.inputs, testid: 'org-board-passport-inputs' }, { heading: m.org_board_passport_used_in(), links: passport.usedIn, testid: 'org-board-passport-used-in' }] as group (group.testid)}
											{#if group.links.length > 0}
												<div class="mt-1 flex min-w-0 flex-col gap-0.5" data-testid={group.testid}>
													<span class="text-xs font-medium text-muted-foreground"
														>{group.heading}</span
													>
													<ul class="m-0 flex list-none flex-col gap-0.5 p-0">
														{#each chainRows(group.links) as row (row.key)}
															<li class="flex min-w-0 flex-col">
																<a
																	class="text-sm underline"
																	href={row.href}
																	target="_blank"
																	rel="noopener noreferrer">{row.label}</a
																>
																<span class="text-xs text-muted-foreground">{row.meta}</span>
															</li>
														{/each}
													</ul>
												</div>
											{/if}
										{/each}
									</li>
								{/each}
							</ul>
						</Collapsible.Content>
					</Collapsible.Root>
				</aside>
			{/if}
		</div>
	{/if}
</div>

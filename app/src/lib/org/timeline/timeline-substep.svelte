<script lang="ts">
	import User from '@lucide/svelte/icons/user';

	import * as m from '#lib/paraglide/messages.js';
	import * as Collapsible from '#lib/shadcn/ui/collapsible/index.js';

	import { nestChromeAttrs } from './timeline-chrome.js';
	import { getTimelineEmbed } from './timeline-context.js';
	import { embedBodyKey } from './timeline-embed-open.svelte.js';
	import { getTimelineModel } from './timeline-model.svelte.js';
	import { timelineFormCache } from './timeline-form-cache.svelte.js';
	import { timelineJustCompleted } from './timeline-just-completed.svelte.js';
	import { getTimelineNestCollapse } from './timeline-nest-collapse.svelte.js';
	import EmbeddedTaskPanel from './embedded-task-panel.svelte';
	import { parseTaskHref } from './timeline-url.js';
	import DraftBozzaMark from '../draft-bozza-mark.svelte';
	import { orgSession } from '../org-app.svelte.js';
	import { streamStatusLabel } from './stream-status-label.js';
	import TimelineHeaderLine from './timeline-header-line.svelte';
	import TimelineRoleBadges from './timeline-role-badges.svelte';
	import { timelineRoleBadgesVisible } from './timeline-role-badge-label.js';
	import { draftMarkVisible } from './timeline-draft-mark.js';
	import {
		blockedPanelMounted,
		embedForcePreviewLocked,
		embedShowsTaskPanel
	} from './timeline-substep-embed.js';
	import { timelineSubstepTrailVisible } from './timeline-substep-trail.js';
	import type { TimelineSubstep } from './types.js';

	type Props = {
		substep: TimelineSubstep;
		/** Hierarchical outline mark, e.g. 2A.1 or 2.1. */
		mark: string;
		stream?: string;
		instance?: string;
	};

	let { substep, mark, stream = '', instance = '' }: Props = $props();

	const timeline = getTimelineEmbed();
	const timelineModel = getTimelineModel();
	const nestCollapse = getTimelineNestCollapse();

	const domId = $derived(substep.substepId.replaceAll('.', '-'));
	const headingId = $derived(`substep-${domId}-heading`);
	const embedBodyId = $derived(`substep-${domId}-embed`);
	const status = $derived(substep.status);
	const doneByMe = $derived(!!substep.doneByMe);
	const statusChipLabel = $derived(
		status ? streamStatusLabel(status, { doneByMe, ended: timelineModel.ended }) : ''
	);
	const nothingText = $derived(
		timelineModel.ended && status !== 'done' ? m.substep_not_done() : m.substep_nothing_to_preview()
	);
	const showStatusChip = $derived(!!timelineModel.presentation.nestStatusChips && !!status);
	const roleBadges = $derived(
		timelineRoleBadgesVisible(timelineModel.presentation.projectAll, substep.roleBadges)
	);
	const submissions = $derived(substep.submissions ?? []);

	const parsed = $derived(substep.href ? parseTaskHref(substep.href, stream, instance) : null);
	const address = $derived(parsed?.address ?? null);
	const seed = $derived(parsed?.seed ?? {});
	const showDraft = $derived.by(() => {
		void orgSession.drafts;
		if (!address) return false;
		const d = orgSession.draftAddress(address, seed);
		return draftMarkVisible({
			status,
			hasDirtyDraft: orgSession.hasDirtyDraft(d.taskPath, d.draftBagInstanceKey)
		});
	});
	const showTrail = $derived(
		timelineSubstepTrailVisible({
			showStatusChip,
			roleBadgeCount: roleBadges.length,
			showDraft
		})
	);
	const focused = $derived.by(() => {
		if (!address) return false;
		return timelineModel.isSelected(address, seed);
	});
	const entry = $derived.by(() => {
		void timelineFormCache.entries;
		if (!address) return undefined;
		return timelineFormCache.get(embedBodyKey(address, seed));
	});
	const confirmRecap = $derived(address ? timeline.confirmRecapFor(address) : false);
	const justCompleted = $derived(address ? timelineJustCompleted.has(address) : false);
	const presentation = $derived(timeline.presentation);
	const panelGate = $derived({
		forceLeafLocked: presentation.forceLeafLocked,
		hasAddress: !!address,
		orgActionable: !!substep.orgActionable,
		confirmRecap,
		justCompleted,
		submissionCount: submissions.length,
		streamStatus: status ?? '',
		formHeld: entry?.unsubmittable === true
	});
	const showTaskPanel = $derived(embedShowsTaskPanel(panelGate));
	const previewLocked = $derived(embedForcePreviewLocked(panelGate));
	const panelMounted = $derived(
		blockedPanelMounted({
			previewLocked,
			blockedReason: substep.blockedReason,
			formStatus: entry?.status
		})
	);
	const orgActionable = $derived(presentation.orgActionable(!!substep.orgActionable));
	const bodyOpen = $derived(address ? timelineModel.isBodyOpen(address, seed) : false);

	let detailsOpen = $state(false);
	const nestOpen = $derived(address ? bodyOpen : detailsOpen);
	const chrome = $derived(
		nestChromeAttrs({
			nest: 'substep',
			status,
			open: nestOpen,
			pageActNowOpen: timelineModel.actNowOpen.pageActNowOpen,
			containsOpenActNow: false,
			archive: timelineModel.presentation.archive
		})
	);
	$effect(() => {
		const e = nestCollapse.epoch;
		if (e === 0) return;
		detailsOpen = false;
	});

	function onBodyOpenChange(next: boolean) {
		if (!address) return;
		timelineModel.setBodyOpen(address, next, seed);
		// Closing must not select — select() always re-opens the body.
		if (next) timelineModel.select(address, seed);
	}
</script>

{#snippet trail()}
	{#if roleBadges.length > 0}
		<TimelineRoleBadges badges={roleBadges} />
	{/if}
	{#if showDraft}
		<DraftBozzaMark />
	{/if}
	{#if showStatusChip}
		<span
			class="status"
			data-status={status}
			data-done-by-me={doneByMe ? 'true' : undefined}
			aria-label={statusChipLabel}
		>
			{#if doneByMe}
				<User
					class="status-done-by-me-icon"
					fill="currentColor"
					strokeWidth={0}
					aria-hidden="true"
				/>
			{/if}
			{statusChipLabel}
		</span>
	{/if}
{/snippet}

<li
	class="substep relative w-full min-w-0 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
	{...chrome}
	data-board-focused={focused ? 'true' : undefined}
>
	{#if address}
		<Collapsible.Root
			class="substep-accordion substep-embed-host group grid w-full min-w-0 gap-0"
			data-testid="actionable-embed"
			data-state={bodyOpen ? 'open' : 'closed'}
			aria-labelledby={headingId}
			open={bodyOpen}
			onOpenChange={onBodyOpenChange}
		>
			<Collapsible.Trigger
				class="timeline-nest-header substep-accordion-summary substep-card-link relative box-border flex min-h-11 w-full max-w-full min-w-0 cursor-pointer items-center gap-2 rounded-none py-2 pr-[calc(var(--org-chevron-pad)+var(--org-chevron-slot))] pl-[var(--org-pad-l)] hover:no-underline"
			>
				{#if showTrail}
					<TimelineHeaderLine {mark} title={substep.title} titleId={headingId} {trail} />
				{:else}
					<TimelineHeaderLine {mark} title={substep.title} titleId={headingId} />
				{/if}
			</Collapsible.Trigger>
			<Collapsible.Content class="min-w-0">
				{#if showTaskPanel}
					{#if (previewLocked || entry?.unsubmittable) && substep.blockedReason}
						<div class="substep-details grid gap-3 px-3 pt-0 pb-3">
							<p
								class="m-0 whitespace-pre-line text-secondary-foreground"
								data-testid="task-blocked-reason"
							>
								{substep.blockedReason}
							</p>
						</div>
					{/if}
					{#if panelMounted}
						<EmbeddedTaskPanel
							{address}
							{entry}
							{seed}
							submitMany={!!substep.submitMany}
							{submissions}
							{focused}
							{confirmRecap}
							{orgActionable}
							{previewLocked}
							disabled={previewLocked}
							open={bodyOpen}
							bodyId={embedBodyId}
							onOpenChange={(next) => timelineModel.setBodyOpen(address, next, seed)}
							onFocus={() => timelineModel.select(address, seed)}
							onCommitted={(outcome) =>
								timeline.onCommitted(address, outcome, { submitMany: !!substep.submitMany, seed })}
							onAcceptStale={() => timeline.acceptStale(address, seed)}
							onDiscard={() => timeline.formDiscarded(address, seed)}
							closed={timelineModel.ended}
						/>
					{/if}
				{:else}
					<div class="substep-details grid gap-3 px-3 pt-0 pb-3">
						{#if substep.blockedReason}
							<p
								class="m-0 whitespace-pre-line text-secondary-foreground"
								data-testid="task-blocked-reason"
							>
								{substep.blockedReason}
							</p>
						{:else}
							<p class="text-secondary-foreground">{nothingText}</p>
						{/if}
					</div>
				{/if}
			</Collapsible.Content>
		</Collapsible.Root>
	{:else}
		<Collapsible.Root
			class="substep-accordion group grid w-full min-w-0 gap-0"
			data-testid={focused ? 'focused-substep' : undefined}
			aria-labelledby={headingId}
			bind:open={detailsOpen}
		>
			<Collapsible.Trigger
				class="timeline-nest-header substep-accordion-summary relative box-border flex min-h-11 w-full max-w-full min-w-0 cursor-pointer items-center gap-2 rounded-none py-2 pr-[calc(var(--org-chevron-pad)+var(--org-chevron-slot))] pl-[var(--org-pad-l)] hover:no-underline"
			>
				{#if showTrail}
					<TimelineHeaderLine {mark} title={substep.title} titleId={headingId} {trail} />
				{:else}
					<TimelineHeaderLine {mark} title={substep.title} titleId={headingId} />
				{/if}
			</Collapsible.Trigger>
			<Collapsible.Content class="min-w-0">
				<div class="substep-details grid gap-3 px-3 pt-0 pb-3">
					{#if substep.blockedReason}
						<p
							class="m-0 whitespace-pre-line text-secondary-foreground"
							data-testid="task-blocked-reason"
						>
							{substep.blockedReason}
						</p>
					{:else}
						<p class="text-secondary-foreground">{nothingText}</p>
					{/if}
				</div>
			</Collapsible.Content>
		</Collapsible.Root>
	{/if}
</li>

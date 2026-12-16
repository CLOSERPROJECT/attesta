<script lang="ts">
	import PlusIcon from '@lucide/svelte/icons/plus';
	import XIcon from '@lucide/svelte/icons/x';
	import { untrack } from 'svelte';
	import { Button } from '#lib/shadcn/ui/button/index.js';
	import * as m from '#lib/paraglide/messages.js';

	import type { CommitOutcome } from '../commit-port.js';
	import TaskForm from '../task-form.svelte';
	import { type TaskAddress, taskAddressKey } from '../task-address.js';
	import type { TimelineSubmission } from './types.js';
	import { timelineFormCache, type TimelineFormEntry } from './timeline-form-cache.svelte.js';
	import { getTimelineRecapCache } from './timeline-recap-cache.svelte.js';
	import TimelineOnceRecap from './timeline-once-recap.svelte';
	import ManyRecapDoneBand from './many-recap-done-band.svelte';
	import {
		initialManyLand,
		reduceManyLand,
		showComposer,
		showDoneBand,
		stayConfirmSurface,
		type ManyLandSurface
	} from './commit-stay-recap.js';
	import { scrollFormIntoView } from './scroll-form-into-view.js';

	type Props = {
		address: TaskAddress;
		entry: TimelineFormEntry | undefined;
		submitMany?: boolean;
		submissions?: TimelineSubmission[];
		focused?: boolean;
		disabled?: boolean;
		/** Stay Commit: land on once-recap / close many composer (no under-form Continue). */
		confirmRecap?: boolean;
		open?: boolean;
		/** When false, stay land shows Done-band / once-recap only (no Add / live form). */
		orgActionable?: boolean;
		/**
		 * Locked / Next preview: empty disabled TaskForm (faded) instead of
		 * once-recap-only / no-composer when !orgActionable.
		 */
		previewLocked?: boolean;
		/** `?seed.*` from timeline href — locks those fields for this embed open. */
		seed?: Record<string, string>;
		/** Optional id for the embed body region (aria-controls). */
		bodyId?: string;
		onOpenChange?: (open: boolean) => void;
		onCommitted?: (outcome: CommitOutcome) => void;
		onFocus?: () => void;
		onAcceptStale?: () => void;
	};

	let {
		address,
		entry,
		submitMany = false,
		submissions = [],
		focused = false,
		disabled = false,
		confirmRecap = false,
		open = true,
		orgActionable = true,
		previewLocked = false,
		seed = {},
		bodyId,
		onOpenChange,
		onCommitted,
		onFocus,
		onAcceptStale
	}: Props = $props();

	const formDisabled = $derived(disabled || previewLocked);

	const status = $derived(entry?.status ?? 'idle');
	const bundle = $derived(entry?.bundle ?? null);
	const error = $derived(entry?.error ?? null);
	const key = $derived(taskAddressKey(address));
	const recapCache = getTimelineRecapCache();
	const recapEntry = $derived.by(() => {
		void recapCache.entries;
		return recapCache.get(key);
	});
	const showOnceRecap = $derived(
		Boolean(confirmRecap) ||
			(recapEntry?.status === 'ready' && (recapEntry.table.rows.length ?? 0) > 0)
	);

	let manySurface = $state<ManyLandSurface>('empty-compose');
	/** Peer filled an empty embed: Done(N) opens so the new row is visible beside the composer. */
	let expandDoneBand = $state(false);

	/** Re-init when address key changes only — remount / draftGeneration / catch-up must not re-reduce. */
	$effect.pre(() => {
		if (!submitMany) return;
		void key;
		expandDoneBand = false;
		manySurface = initialManyLand({
			submissionCount: untrack(() => submissions.length),
			confirmRecap: untrack(() => confirmRecap)
		});
	});

	/** SSE refreshes submissions; empty-compose would otherwise stay latched until a local land event. */
	$effect(() => {
		if (!submitMany || submissions.length === 0) return;
		const next = reduceManyLand(manySurface, { type: 'submissionsAppeared' });
		if (next === manySurface) return;
		manySurface = next;
		expandDoneBand = true;
	});

	/** Land surface can say composing on a done/locked leaf; no composer without orgActionable. */
	const composerVisible = $derived(orgActionable && showComposer(manySurface));
	const doneBandVisible = $derived(showDoneBand(manySurface));

	/** One-shot per confirmRecap edge — parent onOpenChange identity must not re-close Add. */
	let latchedStayConfirm = $state(false);
	$effect(() => {
		if (!confirmRecap) {
			latchedStayConfirm = false;
			return;
		}
		if (stayConfirmSurface(submitMany) !== 'many-recap') return;
		if (latchedStayConfirm) return;
		latchedStayConfirm = true;
		untrack(() => onOpenChange?.(true));
	});

	let formPaneEl = $state<HTMLElement | null>(null);
	/**
	 * One-shot scroll after: opening once, opening many empty-compose (first
	 * submission), or Add → composing. Cleared once the pane is laid out.
	 */
	let pendingFormScroll = $state(false);
	let prevOpen = $state(false);

	function openComposer() {
		manySurface = reduceManyLand(manySurface, { type: 'openComposer' });
		expandDoneBand = false;
		onOpenChange?.(true);
		onFocus?.();
		pendingFormScroll = true;
	}

	$effect.pre(() => {
		// Nest open edge: once form, or many with composer already visible (empty-compose).
		if (open && !prevOpen) pendingFormScroll = true;
		prevOpen = open;
	});

	$effect(() => {
		if (!pendingFormScroll || !open) return;
		if (submitMany && !composerVisible) return;
		const el = formPaneEl;
		if (!el) return;
		// Wait for form height (skeleton → ready) before measuring.
		if (status === 'idle' || status === 'loading') return;
		pendingFormScroll = false;
		// Double rAF: first paint, then post-layout (widgets/fonts) before measure.
		requestAnimationFrame(() => {
			requestAnimationFrame(() => {
				scrollFormIntoView(el);
				// Second pass if the pane grew after the first scroll.
				requestAnimationFrame(() => scrollFormIntoView(el));
			});
		});
	});

	function discardComposer() {
		manySurface = reduceManyLand(manySurface, {
			type: 'discard',
			submissionCount: submissions.length
		});
		expandDoneBand = false;
		timelineFormCache.beginFreshDraft(address);
	}

	/** Every many Commit (incl. 2nd+) — surface owns close; confirmRecap is not a mode event. */
	function onFormCommitted(outcome: CommitOutcome) {
		if (submitMany) {
			manySurface = reduceManyLand(manySurface, { type: 'commitSuccess' });
			expandDoneBand = false;
		}
		onCommitted?.(outcome);
	}
</script>

{#snippet discardAction()}
	<Button
		type="button"
		variant="outline"
		size="sm"
		data-testid="embed-composer-discard"
		onclick={discardComposer}
	>
		<XIcon data-icon="inline-start" aria-hidden="true" />
		{m.embed_composer_discard()}
	</Button>
{/snippet}

{#snippet formPane()}
	{#if !submitMany && confirmRecap}
		<TimelineOnceRecap {address} data-testid="embed-once-recap" />
	{:else if status === 'loading' || status === 'idle'}
		<p class="m-0 text-secondary-foreground" data-testid="embed-form-skeleton">{m.loading()}</p>
	{:else if status === 'error'}
		<p class="text-sm text-red-700" data-testid="embed-form-error" role="alert">
			{error}
		</p>
	{:else if status === 'ready' && bundle}
		{#if entry?.stale}
			<div
				class="flex items-center justify-between gap-2 rounded-md border border-border bg-muted/60 px-3 py-2 text-sm"
				role="status"
				data-testid="embed-stale-notice"
			>
				<span>{m.embed_stale_notice()}</span>
				<Button
					type="button"
					variant="outline"
					size="sm"
					data-testid="embed-stale-reload"
					onclick={() => onAcceptStale?.()}
				>
					{m.embed_stale_reload()}
				</Button>
			</div>
		{/if}
		{#key `${entry?.draftGeneration ?? 0}|${Object.keys(seed).sort().join(',')}`}
			<TaskForm
				stream={address.stream}
				instance={address.instance}
				jobId={address.jobId}
				taskId={address.taskId}
				jobInstanceId={address.jobInstanceId}
				{bundle}
				provisionalJob={address.provisionalJob}
				{seed}
				disabled={formDisabled}
				omitSubmit={previewLocked}
				submitStart={submitMany && manySurface === 'composing' ? discardAction : undefined}
				onCommitted={onFormCommitted}
			/>
		{/key}
		{#if !submitMany && showOnceRecap}
			<TimelineOnceRecap {address} data-testid="embed-once-recap" />
		{/if}
	{/if}
{/snippet}

<div
	class="substep-embed"
	data-testid="embedded-task-panel"
	data-address-key={key}
	data-focused={focused ? '1' : '0'}
	data-composer={submitMany ? (composerVisible ? 'open' : 'closed') : undefined}
	data-open={open ? '1' : '0'}
	data-confirm-recap={confirmRecap ? '1' : '0'}
	data-preview-locked={previewLocked ? '1' : undefined}
>
	{#if open}
		<div
			id={bodyId}
			class={[
				'substep-org-body grid w-full min-w-0 gap-11',
				previewLocked && 'substep-form-preview'
			]}
			data-testid="embed-panel-body"
			data-preview-locked={previewLocked ? '1' : undefined}
		>
			{#if submitMany}
				{#if doneBandVisible && !address.provisionalJob && address.jobInstanceId}
					<ManyRecapDoneBand {address} formActive={composerVisible} expandDone={expandDoneBand} />
				{/if}
				{#if orgActionable}
					<div data-testid="embed-composer-region">
						{#if !composerVisible}
							<div class="flex justify-center">
								<Button
									type="button"
									variant="default"
									size="default"
									class="w-56 max-w-full shrink"
									data-testid="embed-composer-open"
									onclick={openComposer}
								>
									<PlusIcon data-icon="inline-start" aria-hidden="true" />
									{m.embed_composer_add()}
								</Button>
							</div>
						{:else}
							<div class="outline-none" data-testid="embed-form-pane" bind:this={formPaneEl}>
								{@render formPane()}
							</div>
						{/if}
					</div>
				{:else if previewLocked}
					<div class="outline-none" data-testid="embed-form-pane" bind:this={formPaneEl}>
						{@render formPane()}
					</div>
				{/if}
			{:else if !orgActionable && !previewLocked}
				<TimelineOnceRecap {address} data-testid="embed-once-recap" />
			{:else}
				<div class="outline-none" data-testid="embed-form-pane" bind:this={formPaneEl}>
					{@render formPane()}
				</div>
			{/if}
		</div>
	{/if}
</div>

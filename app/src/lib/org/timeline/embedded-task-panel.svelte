<script lang="ts">
	import XIcon from '@lucide/svelte/icons/x';
	import { tick, untrack } from 'svelte';
	import { searchParams } from 'sv-router';
	import { Button } from '#lib/shadcn/ui/button/index.js';
	import * as m from '#lib/paraglide/messages.js';

	import type { CommitOutcome } from '../commit-port.js';
	import { orgSession } from '../org-app.svelte.js';
	import TaskForm from '../task-form.svelte';
	import ScopeTabs from '../scope-tabs.svelte';
	import { resolveActiveScope, SCOPE_SEARCH_KEY, withRecapCounts } from '../scope-options.js';
	import { taskFormOpeningKey } from '../form/task-form-opening.js';
	import { type TaskAddress, taskAddressKey } from '../task-address.js';
	import type { TimelineSubmission } from './types.js';
	import type { TimelineFormEntry } from './timeline-form-cache.svelte.js';
	import { getTimelineRecapCache } from './timeline-recap-cache.svelte.js';
	import HeldFormNotice from './held-form-notice.svelte';
	import TimelineOnceRecap from './timeline-once-recap.svelte';
	import ManyRecapDoneBand from './many-recap-done-band.svelte';
	import { manyChrome, stayConfirmSurface } from './commit-stay-recap.js';
	import { resetComposerDraft } from './reset-composer-draft.js';
	import { scrollFormIntoView } from './scroll-form-into-view.js';

	type Props = {
		address: TaskAddress;
		entry: TimelineFormEntry | undefined;
		submitMany?: boolean;
		submissions?: TimelineSubmission[];
		focused?: boolean;
		disabled?: boolean;
		/** Stay Commit: land on once-recap / keep many body open (no under-form Continue). */
		confirmRecap?: boolean;
		open?: boolean;
		/** When false, stay land shows Done-band / once-recap only (no live form). */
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
		closed?: boolean;
		onOpenChange?: (open: boolean) => void;
		onCommitted?: (outcome: CommitOutcome) => void;
		onFocus?: () => void;
		onAcceptStale?: () => Promise<void>;
		/** The operator cleared the form: it has to reopen. */
		onDiscard: () => void;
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
		closed = false,
		onOpenChange,
		onCommitted,
		onFocus,
		onAcceptStale,
		onDiscard
	}: Props = $props();

	/** The operator's form stays up, but the Task takes no Commit any more. */
	const unsubmittable = $derived(entry?.unsubmittable === true);
	const formDisabled = $derived(disabled || previewLocked || unsubmittable);

	const status = $derived(entry?.status ?? 'idle');
	const bundle = $derived(entry?.bundle ?? null);
	const error = $derived(entry?.error ?? null);
	const key = $derived(taskAddressKey(address));
	const recapCache = getTimelineRecapCache();
	const recapEntry = $derived.by(() => {
		void recapCache.entries;
		return recapCache.get(key);
	});

	const bundleScopeOptions = $derived(bundle?.scope?.options ?? []);
	const scopeOptions = $derived(
		withRecapCounts(
			bundleScopeOptions,
			recapEntry?.status === 'ready' ? recapEntry.table.scope?.options : undefined
		)
	);
	// Keyed on bundle options only, so the Recap landing never moves the tab or remounts the form.
	const scopeKey = $derived.by(() => {
		const raw = searchParams.get(SCOPE_SEARCH_KEY);
		return resolveActiveScope(bundleScopeOptions, raw == null ? null : String(raw));
	});
	const scopeBusy = $derived(recapCache.busy(address));

	function changeScope(next: string) {
		searchParams.set(SCOPE_SEARCH_KEY, next, { replace: true });
	}

	// Re-syncs the Recap when ?scope= changes without a tab click (history entries pushed by other navigations, links).
	$effect(() => {
		void scopeKey;
		untrack(() => void recapCache.showActiveScope());
	});

	const showOnceRecap = $derived(
		Boolean(confirmRecap) || (recapEntry?.status === 'ready' && recapEntry.table.total > 0)
	);

	const chrome = $derived(
		manyChrome({
			submissionCount: submissions.length,
			orgActionable,
			provisionalJob: address.provisionalJob,
			jobInstanceId: address.jobInstanceId
		})
	);
	const composerVisible = $derived(
		unsubmittable || (submitMany ? chrome.composerVisible : orgActionable)
	);
	const doneBandVisible = $derived(chrome.doneBandVisible);

	const draftAddr = $derived(orgSession.draftAddress(address, seed));
	const draftDirty = $derived.by(() => {
		void orgSession.drafts;
		return orgSession.hasDirtyDraft(draftAddr.taskPath, draftAddr.draftBagInstanceKey);
	});

	/** One-shot per confirmRecap edge — parent onOpenChange identity must not re-close body. */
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

	let panelEl = $state<HTMLElement | null>(null);
	let formPaneEl = $state<HTMLElement | null>(null);
	/**
	 * One-shot scroll after: opening once, or opening many with composer visible.
	 * Cleared once the pane is laid out.
	 */
	let pendingFormScroll = $state(false);
	let prevOpen = $state(false);

	$effect.pre(() => {
		if (open && !prevOpen) pendingFormScroll = true;
		prevOpen = open;
	});

	$effect(() => {
		if (!pendingFormScroll || !open) return;
		if (submitMany && !composerVisible) return;
		const el = formPaneEl;
		if (!el) return;
		// Measure after the form leaves its skeleton, else the height is wrong.
		if (status === 'idle' || status === 'loading') return;
		pendingFormScroll = false;
		// Double rAF: widgets and fonts settle after first paint.
		requestAnimationFrame(() => {
			requestAnimationFrame(() => {
				scrollFormIntoView(el);
				// Again in case the pane grew after the first scroll.
				requestAnimationFrame(() => scrollFormIntoView(el));
			});
		});
	});

	function discardComposer() {
		resetComposerDraft(address, draftAddr, {
			clearDraft: orgSession.clearDraft,
			beginFreshDraft: onDiscard
		});
	}

	/** The clicked button goes with the notice: keep the keyboard on the form, or on the Task when the form went too. */
	async function acceptNewest() {
		const taskHeader = panelEl
			?.closest('[data-testid="actionable-embed"]')
			?.querySelector<HTMLElement>('.substep-accordion-summary');
		await onAcceptStale?.();
		await tick();
		if (document.activeElement && document.activeElement !== document.body) return;
		(formPaneEl ?? taskHeader)?.focus();
	}

	function onFormCommitted(outcome: CommitOutcome) {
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
	{:else if status === 'error' && previewLocked}
		<p class="m-0 text-secondary-foreground">{m.substep_nothing_to_preview()}</p>
	{:else if status === 'error'}
		<p class="text-sm text-destructive" data-testid="embed-form-error" role="alert">
			{error}
		</p>
	{:else if entry?.status === 'ready' && bundle}
		<HeldFormNotice {entry} {draftDirty} {closed} onAccept={acceptNewest} />
		<!-- The live form reads the Draft only at mount: remount when its opening would differ. -->
		{#key taskFormOpeningKey(draftAddr, scopeKey)}
			<TaskForm
				stream={address.stream}
				instance={address.instance}
				jobId={address.jobId}
				taskId={address.taskId}
				jobInstanceId={address.jobInstanceId}
				{bundle}
				provisionalJob={address.provisionalJob}
				{seed}
				{scopeKey}
				draftGeneration={entry?.draftGeneration ?? 0}
				disabled={formDisabled}
				omitSubmit={previewLocked || unsubmittable}
				submitStart={submitMany && draftDirty && !unsubmittable ? discardAction : undefined}
				onCommitted={onFormCommitted}
			/>
		{/key}
		{#if !submitMany && showOnceRecap}
			<TimelineOnceRecap {address} data-testid="embed-once-recap" />
		{/if}
	{/if}
{/snippet}

<div
	bind:this={panelEl}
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
				'substep-org-body grid w-full min-w-0 grid-cols-1 gap-11',
				previewLocked && 'substep-form-preview'
			]}
			data-testid="embed-panel-body"
			data-preview-locked={previewLocked ? '1' : undefined}
		>
			{#if scopeOptions.length > 0}
				<!-- Negative margin: the body's gap-11 is for panes, not a tab strip. -->
				<div class="-mb-8">
					<ScopeTabs
						options={scopeOptions}
						active={scopeKey}
						busy={scopeBusy}
						onChange={changeScope}
					/>
				</div>
			{/if}
			{#if submitMany}
				{#if doneBandVisible}
					<ManyRecapDoneBand {address} composerVisible={chrome.composerVisible} />
				{/if}
				{#if composerVisible}
					<div data-testid="embed-composer-region">
						<div
							class="outline-none"
							tabindex="-1"
							data-testid="embed-form-pane"
							bind:this={formPaneEl}
							onfocusin={() => onFocus?.()}
						>
							{@render formPane()}
						</div>
					</div>
				{:else if previewLocked}
					<div
						class="outline-none"
						tabindex="-1"
						data-testid="embed-form-pane"
						bind:this={formPaneEl}
					>
						{@render formPane()}
					</div>
				{/if}
			{:else if !composerVisible && !previewLocked}
				<TimelineOnceRecap
					{address}
					emptyText={closed ? m.recap_empty() : undefined}
					data-testid="embed-once-recap"
				/>
			{:else}
				<div
					class="outline-none"
					tabindex="-1"
					data-testid="embed-form-pane"
					bind:this={formPaneEl}
				>
					{@render formPane()}
				</div>
			{/if}
		</div>
	{/if}
</div>

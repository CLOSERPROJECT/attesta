<script lang="ts">
	import XIcon from '@lucide/svelte/icons/x';
	import { untrack } from 'svelte';
	import { searchParams } from 'sv-router';
	import { Button } from '#lib/shadcn/ui/button/index.js';
	import * as m from '#lib/paraglide/messages.js';

	import type { CommitOutcome } from '../commit-port.js';
	import { draftAddressForTask } from '../drafts.js';
	import { orgSession } from '../org-app.svelte.js';
	import TaskForm from '../task-form.svelte';
	import ScopeTabs from '../scope-tabs.svelte';
	import { catalogScopeOptions, resolveActiveScope } from '../scope-options.js';
	import { catalogsFromBundleBindings } from '../form/task-form-bundle.js';
	import { type TaskAddress, taskAddressKey } from '../task-address.js';
	import type { TimelineSubmission } from './types.js';
	import { timelineFormCache, type TimelineFormEntry } from './timeline-form-cache.svelte.js';
	import { getTimelineRecapCache } from './timeline-recap-cache.svelte.js';
	import TimelineOnceRecap from './timeline-once-recap.svelte';
	import ManyRecapDoneBand from './many-recap-done-band.svelte';
	import { manyChrome, stayConfirmSurface } from './commit-stay-recap.js';
	import { resetComposerDraft } from './reset-composer-draft.js';
	import { SCOPE_SEARCH_KEY } from '../scope-options.js';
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

	const scopeOptions = $derived(
		recapEntry?.table.scope?.options ??
			(bundle?.scope
				? catalogScopeOptions(catalogsFromBundleBindings(bundle.bindings), bundle.scope.from)
				: [])
	);
	const scopeKey = $derived.by(() => {
		const raw = searchParams.get(SCOPE_SEARCH_KEY);
		return resolveActiveScope(scopeOptions, raw == null ? null : String(raw));
	});
	const scopeBusy = $derived(recapEntry?.pendingScope != null);

	$effect(() => {
		const table = recapEntry?.status === 'ready' ? recapEntry.table : null;
		if (!table?.scope || scopeKey === '') return;
		if ((recapEntry?.pendingScope ?? table.scope.active) === scopeKey) return;
		untrack(() => void recapCache.showScope(address, scopeKey));
	});

	function changeScope(next: string) {
		searchParams.set(SCOPE_SEARCH_KEY, next, { replace: true });
	}

	const showOnceRecap = $derived(
		Boolean(confirmRecap) || (recapEntry?.status === 'ready' && (recapEntry.table?.total ?? 0) > 0)
	);

	const chrome = $derived(
		manyChrome({
			submissionCount: submissions.length,
			orgActionable,
			provisionalJob: address.provisionalJob,
			jobInstanceId: address.jobInstanceId
		})
	);
	const composerVisible = $derived(submitMany ? chrome.composerVisible : orgActionable);
	const doneBandVisible = $derived(chrome.doneBandVisible);

	const draftAddr = $derived(
		draftAddressForTask({
			jobId: address.jobId,
			taskId: address.taskId,
			jobInstanceId: address.jobInstanceId,
			seed: Object.keys(seed).length > 0 ? seed : undefined
		})
	);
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

	let formPaneEl = $state<HTMLElement | null>(null);
	/**
	 * One-shot scroll after: opening once, or opening many with composer visible.
	 * Cleared once the pane is laid out.
	 */
	let pendingFormScroll = $state(false);
	let prevOpen = $state(false);

	$effect.pre(() => {
		// Nest open edge: once form, or many with composer already visible.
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
		resetComposerDraft(address, seed, {
			clearDraft: orgSession.clearDraft,
			beginFreshDraft: (addr) => timelineFormCache.beginFreshDraft(addr)
		});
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
		<!-- scopeKey: the live form reads the draft only at mount, so a tab switch remounts. -->
		{#key `${entry?.draftGeneration ?? 0}|${Object.keys(seed).sort().join(',')}|${scopeKey}`}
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
				disabled={formDisabled}
				omitSubmit={previewLocked}
				submitStart={submitMany && draftDirty ? discardAction : undefined}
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
			{#if scopeOptions.length > 0}
				<!-- Pull the strip toward the recap below; the body's gap-11 is for panes, not a tab strip. -->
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
					<ManyRecapDoneBand {address} formActive={chrome.formActive} />
				{/if}
				{#if composerVisible}
					<div data-testid="embed-composer-region">
						<div
							class="outline-none"
							data-testid="embed-form-pane"
							bind:this={formPaneEl}
							onfocusin={() => onFocus?.()}
						>
							{@render formPane()}
						</div>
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

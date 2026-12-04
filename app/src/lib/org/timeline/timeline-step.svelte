<script lang="ts">
	import { untrack } from 'svelte';
	import * as Collapsible from '#lib/shadcn/ui/collapsible/index.js';

	import {
		getBoardTimelineModel,
		type VisibleStep
	} from '../board/board-timeline-model.svelte.js';
	import { displayStepTitle } from './outline-label.js';
	import { nestStatusChipVisible, streamStatusLabel } from './stream-status-label.js';
	import TimelineHeaderLine from './timeline-header-line.svelte';
	import TimelineRow from './timeline-row.svelte';
	import TimelineSubstep from './timeline-substep.svelte';

	type Props = {
		projected: VisibleStep;
		stream?: string;
		instance?: string;
	};

	let { projected, stream = '', instance = '' }: Props = $props();

	const timelineModel = getBoardTimelineModel();

	const step = $derived(projected.step);
	const stepDomId = $derived(`stream-timeline-step-${step.stepId}`);
	const summaryDomId = $derived(`${stepDomId}-summary`);
	const stepMark = $derived(projected.mark);
	const title = $derived(displayStepTitle(step.title));
	const status = $derived(step.status);
	const statusChipLabel = $derived(status ? streamStatusLabel(status) : '');
	const showStatusChip = $derived(
		nestStatusChipVisible(status, {
			nestStatusChips: timelineModel.chrome.nestStatusChips
		})
	);
	const visibleRows = $derived(projected.rows ?? []);
	const visibleSubsteps = $derived(projected.substeps ?? []);

	let open = $state(Boolean(untrack(() => step.expanded)));

	function onOpenChange(next: boolean) {
		open = next;
		if (!next) {
			const subs = [
				...(step.substeps ?? []),
				...(step.rows ?? []).flatMap((r) => r.substeps)
			];
			timelineModel.closeLeavesUnder(subs);
		}
	}
</script>

<Collapsible.Root
	class="stream-timeline-step group relative box-border w-full min-w-0 overflow-visible"
	id={stepDomId}
	data-nest="step"
	data-status={status || undefined}
	{open}
	{onOpenChange}
>
	<div class="org-nest-lead" aria-hidden="true"></div>
	<Collapsible.Trigger
		class="stream-timeline-step-summary relative box-border flex min-h-11 min-w-0 max-w-full w-full cursor-pointer items-center gap-2 rounded-none py-2 pl-[var(--org-pad-l)] pr-[calc(var(--org-chevron-pad)+var(--org-chevron-slot))] hover:no-underline"
		id={summaryDomId}
		aria-labelledby={summaryDomId}
	>
		{#if showStatusChip}
			<TimelineHeaderLine mark={stepMark} {title}>
				{#snippet trail()}
					<span class="status" data-status={status} aria-label={statusChipLabel}>{statusChipLabel}</span>
				{/snippet}
			</TimelineHeaderLine>
		{:else}
			<TimelineHeaderLine mark={stepMark} {title} />
		{/if}
	</Collapsible.Trigger>
	<Collapsible.Content class="min-w-0 group-data-[state=open]:pt-3">
		{#if visibleRows.length > 0}
			<ul
				class="stream-timeline-rows box-border mt-0 mb-0 ml-[var(--org-pad-l)] mr-0 flex w-[calc(100%-var(--org-pad-l))] max-w-[calc(100%-var(--org-pad-l))] min-w-0 list-none flex-col gap-(--org-gap-row) p-0"
			>
				{#each visibleRows as entry (entry.row.id)}
					<li class="stream-timeline-row min-w-0">
						<TimelineRow projected={entry} {stream} {instance} />
					</li>
				{/each}
			</ul>
		{:else}
			<ul
				class="stream-timeline-substeps box-border mt-0 mb-0 ml-[var(--org-pad-l)] mr-0 flex w-[calc(100%-var(--org-pad-l))] max-w-[calc(100%-var(--org-pad-l))] min-w-0 list-none flex-col gap-(--org-gap-leaf) p-0"
			>
				{#each visibleSubsteps as entry (entry.sub.substepId)}
					<TimelineSubstep
						substep={entry.sub}
						mark={entry.mark}
						{stream}
						{instance}
					/>
				{/each}
			</ul>
		{/if}
	</Collapsible.Content>
</Collapsible.Root>

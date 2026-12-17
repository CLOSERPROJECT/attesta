<script lang="ts">
	import { untrack } from 'svelte';
	import * as Collapsible from '#lib/shadcn/ui/collapsible/index.js';

	import { nestChromeAttrs } from './timeline-chrome.js';
	import { getTimelineEmbed } from './timeline-context.js';
	import { getTimelineModel, type VisibleStep } from './timeline-model.svelte.js';
	import { displayStepTitle } from './outline-label.js';
	import { nestOpenForShowAll, nestOpenOnPaint } from './timeline-nest-open.js';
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

	const timelineModel = getTimelineModel();
	const timeline = getTimelineEmbed();

	const step = $derived(projected.step);
	const stepDomId = $derived(`stream-timeline-step-${step.stepId}`);
	const summaryDomId = $derived(`${stepDomId}-summary`);
	const stepMark = $derived(projected.mark);
	const title = $derived(displayStepTitle(step.title));
	const status = $derived(step.status);
	const statusChipLabel = $derived(status ? streamStatusLabel(status) : '');
	const showStatusChip = $derived(
		nestStatusChipVisible(status, { nestStatusChips: timelineModel.presentation.nestStatusChips })
	);
	const visibleRows = $derived(projected.rows ?? []);
	const visibleSubsteps = $derived(projected.substeps ?? []);

	let open = $state(
		nestOpenOnPaint({
			dtoExpanded: step.expanded,
			hasProjectedChildren:
				(projected.rows?.length ?? 0) > 0 || (projected.substeps?.length ?? 0) > 0,
			nestInitiallyOpen: (dto) => timeline.presentation.nestInitiallyOpen(dto)
		})
	);

	$effect(() => {
		// untrack open: reading it as a dep would re-fire this effect when we assign open.
		open = nestOpenForShowAll(untrack(() => open), timelineModel.presentation.projectAll);
	});

	const chrome = $derived(
		nestChromeAttrs({
			nest: 'step',
			status,
			open,
			pageActNowOpen: timelineModel.actNowOpen.pageActNowOpen,
			containsOpenActNow: timelineModel.actNowOpen.stepIds.includes(step.stepId),
			archive: timelineModel.presentation.archive
		})
	);

	function onOpenChange(next: boolean) {
		open = next;
		if (!next) {
			const subs = [...(step.substeps ?? []), ...(step.rows ?? []).flatMap((r) => r.substeps)];
			timelineModel.closeLeavesUnder(subs);
		}
	}
</script>

<Collapsible.Root
	class="stream-timeline-step group box-border w-full min-w-0 overflow-visible"
	id={stepDomId}
	{...chrome}
	{open}
	{onOpenChange}
>
	<Collapsible.Trigger
		class="timeline-nest-header stream-timeline-step-summary relative box-border flex min-h-11 w-full max-w-full min-w-0 cursor-pointer items-center gap-2 rounded-none py-2 pr-[calc(var(--org-chevron-pad)+var(--org-chevron-slot))] pl-[var(--org-pad-l)] hover:no-underline"
		id={summaryDomId}
		aria-labelledby={summaryDomId}
	>
		{#if showStatusChip}
			<TimelineHeaderLine mark={stepMark} {title}>
				{#snippet trail()}
					<span class="status" data-status={status} aria-label={statusChipLabel}
						>{statusChipLabel}</span
					>
				{/snippet}
			</TimelineHeaderLine>
		{:else}
			<TimelineHeaderLine mark={stepMark} {title} />
		{/if}
	</Collapsible.Trigger>
	<Collapsible.Content class="min-w-0 group-data-[state=open]:pt-3">
		{#if visibleRows.length > 0}
			<ul
				class="stream-timeline-rows mt-0 mr-0 mb-0 ml-[var(--org-pad-l)] box-border flex w-[calc(100%-var(--org-pad-l))] max-w-[calc(100%-var(--org-pad-l))] min-w-0 list-none flex-col gap-(--org-gap-row) p-0"
			>
				{#each visibleRows as entry (entry.row.id)}
					<li class="stream-timeline-row min-w-0">
						<TimelineRow projected={entry} {stream} {instance} />
					</li>
				{/each}
			</ul>
		{:else}
			<ul
				class="stream-timeline-substeps mt-0 mr-0 mb-0 ml-[var(--org-pad-l)] box-border flex w-[calc(100%-var(--org-pad-l))] max-w-[calc(100%-var(--org-pad-l))] min-w-0 list-none flex-col gap-(--org-gap-leaf) p-0"
			>
				{#each visibleSubsteps as entry (entry.sub.substepId)}
					<TimelineSubstep substep={entry.sub} mark={entry.mark} {stream} {instance} />
				{/each}
			</ul>
		{/if}
	</Collapsible.Content>
</Collapsible.Root>

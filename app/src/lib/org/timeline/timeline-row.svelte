<script lang="ts">
	import { untrack } from 'svelte';
	import * as Collapsible from '#lib/shadcn/ui/collapsible/index.js';

	import { nestChromeAttrs } from './timeline-chrome.js';
	import { getTimelineEmbed } from './timeline-context.js';
	import { getTimelineModel, type VisibleRow } from './timeline-model.svelte.js';
	import { nestOpenForShowAll, nestOpenOnPaint } from './timeline-nest-open.js';
	import { nestStatusChipVisible, streamStatusLabel } from './stream-status-label.js';
	import TimelineHeaderLine from './timeline-header-line.svelte';
	import TimelineSubstep from './timeline-substep.svelte';

	type Props = {
		projected: VisibleRow;
		stream?: string;
		instance?: string;
	};

	let { projected, stream = '', instance = '' }: Props = $props();

	const timelineModel = getTimelineModel();
	const timeline = getTimelineEmbed();

	const row = $derived(projected.row);
	const mark = $derived(projected.mark);
	const status = $derived(row.status);
	const statusChipLabel = $derived(status ? streamStatusLabel(status) : '');
	const showStatusChip = $derived(
		nestStatusChipVisible(status, { nestStatusChips: timelineModel.presentation.nestStatusChips })
	);
	const visibleSubsteps = $derived(projected.substeps);

	/** Hold full ring, then CSS fade (must match --sse-appear-ring-ms for the fade leg). */
	const HOLD_MS = 600;
	const FADE_MS = 700;

	let phase: 'off' | 'on' | 'fade' = $state('off');

	$effect(() => {
		const rowId = row.id;
		const justAppeared = timelineModel.isRowJustAppeared(rowId);
		if (!justAppeared) {
			phase = 'off';
			return;
		}
		phase = 'on';
		const fadeAt = setTimeout(() => {
			phase = 'fade';
		}, HOLD_MS);
		const offAt = setTimeout(() => {
			phase = 'off';
			timelineModel.clearRowAppeared(rowId);
		}, HOLD_MS + FADE_MS);
		return () => {
			clearTimeout(fadeAt);
			clearTimeout(offAt);
		};
	});

	let open = $state(
		nestOpenOnPaint({
			dtoExpanded: row.expanded,
			hasProjectedChildren: projected.substeps.length > 0,
			nestInitiallyOpen: (dto) => timeline.presentation.nestInitiallyOpen(dto)
		})
	);

	$effect(() => {
		// untrack open: reading it as a dep would re-fire this effect when we assign open.
		open = nestOpenForShowAll(untrack(() => open), timelineModel.presentation.projectAll);
	});

	const chrome = $derived(
		nestChromeAttrs({
			nest: 'row',
			status,
			open,
			pageActNowOpen: timelineModel.actNowOpen.pageActNowOpen,
			containsOpenActNow: timelineModel.actNowOpen.rowIds.includes(row.id),
			archive: timelineModel.presentation.archive
		})
	);

	function onOpenChange(next: boolean) {
		open = next;
		if (!next) {
			timelineModel.closeLeavesUnder(row.substeps);
		}
	}
</script>

<Collapsible.Root
	class="stream-timeline-row-accordion group box-border w-full min-w-0 overflow-visible"
	id={`stream-timeline-row-${row.id.replaceAll('.', '-')}`}
	{...chrome}
	data-just-appeared={phase === 'on' ? '1' : undefined}
	data-just-appeared-fade={phase === 'fade' ? '1' : undefined}
	data-testid={phase !== 'off' ? 'timeline-row-just-appeared' : undefined}
	{open}
	{onOpenChange}
>
	<Collapsible.Trigger
		class="timeline-nest-header stream-timeline-row-summary relative box-border flex min-h-11 w-full max-w-full min-w-0 cursor-pointer items-center gap-2 rounded-none py-2 pr-[calc(var(--org-chevron-pad)+var(--org-chevron-slot))] pl-[var(--org-pad-l)] hover:no-underline"
	>
		{#if showStatusChip}
			<TimelineHeaderLine {mark} title={row.label}>
				{#snippet trail()}
					<span class="status" data-status={status} aria-label={statusChipLabel}
						>{statusChipLabel}</span
					>
				{/snippet}
			</TimelineHeaderLine>
		{:else}
			<TimelineHeaderLine {mark} title={row.label} />
		{/if}
	</Collapsible.Trigger>
	<Collapsible.Content class="min-w-0 group-data-[state=open]:pt-3">
		<ul
			class="stream-timeline-substeps mt-0 mr-0 mb-0 ml-[var(--org-pad-l)] box-border flex w-[calc(100%-var(--org-pad-l))] max-w-[calc(100%-var(--org-pad-l))] min-w-0 list-none flex-col gap-(--org-gap-leaf) p-0"
		>
			{#each visibleSubsteps as entry (entry.sub.substepId)}
				<TimelineSubstep substep={entry.sub} mark={entry.mark} {stream} {instance} />
			{/each}
		</ul>
	</Collapsible.Content>
</Collapsible.Root>

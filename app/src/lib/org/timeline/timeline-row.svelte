<script lang="ts">
	import { untrack } from 'svelte';
	import * as Collapsible from '#lib/shadcn/ui/collapsible/index.js';

	import {
		getBoardTimelineModel,
		type VisibleRow
	} from '../board/board-timeline-model.svelte.js';
	import { nestStatusChipVisible, streamStatusLabel } from './stream-status-label.js';
	import TimelineHeaderLine from './timeline-header-line.svelte';
	import TimelineSubstep from './timeline-substep.svelte';

	type Props = {
		projected: VisibleRow;
		stream?: string;
		instance?: string;
	};

	let { projected, stream = '', instance = '' }: Props = $props();

	const timelineModel = getBoardTimelineModel();

	const row = $derived(projected.row);
	const mark = $derived(projected.mark);
	const status = $derived(row.status);
	const statusChipLabel = $derived(status ? streamStatusLabel(status) : '');
	const showStatusChip = $derived(
		nestStatusChipVisible(status, {
			nestStatusChips: timelineModel.chrome.nestStatusChips
		})
	);
	const visibleSubsteps = $derived(projected.substeps);

	let open = $state(Boolean(untrack(() => row.expanded)));

	function onOpenChange(next: boolean) {
		open = next;
		if (!next) {
			timelineModel.closeLeavesUnder(row.substeps);
		}
	}
</script>

<Collapsible.Root
	class="stream-timeline-row-accordion"
	id={`stream-timeline-row-${row.id.replaceAll('.', '-')}`}
	data-nest="row"
	data-status={status || undefined}
	{open}
	{onOpenChange}
>
	<Collapsible.Trigger class="stream-timeline-row-summary w-full items-center hover:no-underline">
		{#if showStatusChip}
			<TimelineHeaderLine {mark} title={row.label}>
				{#snippet trail()}
					<span class="status" data-status={status} aria-label={statusChipLabel}>{statusChipLabel}</span>
				{/snippet}
			</TimelineHeaderLine>
		{:else}
			<TimelineHeaderLine {mark} title={row.label} />
		{/if}
	</Collapsible.Trigger>
	<Collapsible.Content>
		<ul class="stream-timeline-substeps">
			{#each visibleSubsteps as entry (entry.sub.substepId)}
				<TimelineSubstep
					substep={entry.sub}
					mark={entry.mark}
					{stream}
					{instance}
				/>
			{/each}
		</ul>
	</Collapsible.Content>
</Collapsible.Root>

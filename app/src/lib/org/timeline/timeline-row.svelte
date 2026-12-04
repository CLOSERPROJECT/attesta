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

	let open = $state(Boolean(untrack(() => row.expanded)));

	function onOpenChange(next: boolean) {
		open = next;
		if (!next) {
			timelineModel.closeLeavesUnder(row.substeps);
		}
	}
</script>

<Collapsible.Root
	class="stream-timeline-row-accordion group relative box-border w-full min-w-0 overflow-visible"
	id={`stream-timeline-row-${row.id.replaceAll('.', '-')}`}
	data-nest="row"
	data-status={status || undefined}
	data-just-appeared={phase === 'on' ? '1' : undefined}
	data-just-appeared-fade={phase === 'fade' ? '1' : undefined}
	data-testid={phase !== 'off' ? 'timeline-row-just-appeared' : undefined}
	{open}
	{onOpenChange}
>
	<div class="org-nest-lead" aria-hidden="true"></div>
	<Collapsible.Trigger
		class="stream-timeline-row-summary relative box-border flex min-h-11 min-w-0 max-w-full w-full cursor-pointer items-center gap-2 rounded-none py-2 pl-[var(--org-pad-l)] pr-[calc(var(--org-chevron-pad)+var(--org-chevron-slot))] hover:no-underline"
	>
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
	<Collapsible.Content class="min-w-0 group-data-[state=open]:pt-3">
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
	</Collapsible.Content>
</Collapsible.Root>

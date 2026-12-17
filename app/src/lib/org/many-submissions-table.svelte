<script lang="ts">
	import Check from '@lucide/svelte/icons/check';
	import X from '@lucide/svelte/icons/x';
	import * as m from '#lib/paraglide/messages.js';
	import { untrack } from 'svelte';

	import HttpLinkStrip from './form/http-link-strip.svelte';
	import { claimJustCompletedWash } from './many-recap-just-completed-wash.js';
	import {
		formatSubmissionTimestamp,
		formatSubmissionUser,
		recapRowMatchesSubmissionId
	} from './submission-table.js';
	import type { TaskRecapTable } from './task-recap-port.js';
	import { formatFactValue, recapBoolAriaLabel } from './worklist-overview.js';

	type Props = {
		table: TaskRecapTable;
		/** Just-completed Commit submissionId (Submission.timestamp) to highlight. */
		highlightSubmissionId?: string;
		/** Soft cell colors while an embed composer is open; otherwise foreground. */
		muted?: boolean;
		/** The highlight's one-shot wash started; `table` may still be a stale page. */
		onHighlightWash?: () => void;
		'data-testid'?: string;
	};

	/** Hold full primary tint, then CSS bg fade (must match --many-recap-wash-ms). */
	const HIGHLIGHT_HOLD_MS = 4000;
	const HIGHLIGHT_FADE_MS = 700;

	let {
		table,
		highlightSubmissionId,
		muted = false,
		onHighlightWash,
		'data-testid': testId
	}: Props = $props();
	const resolvedTestId = $derived(testId ?? 'many-submissions-table');

	const tone = $derived(muted ? 'text-muted-foreground' : 'text-foreground');
	/** Keep the last-row rule when a pager sits under a partial page. */
	const keepLastBorder = $derived(table.total > table.rows.length);

	const showLinksColumn = $derived(table.rows.some((row) => (row.links?.length ?? 0) > 0));
	const colCount = $derived(table.columns.length + 2 + (showLinksColumn ? 1 : 0));

	/** Local bg highlight only — pin may remain for timeline `has()`. */
	let phase: 'off' | 'on' | 'fade' = $state('off');

	$effect(() => {
		const id = highlightSubmissionId;
		// One-shot per id: Done collapsible remount must not restart the wash.
		if (!claimJustCompletedWash(id)) {
			phase = 'off';
			return;
		}
		phase = 'on';
		untrack(() => onHighlightWash?.());
		const fadeAt = setTimeout(() => {
			phase = 'fade';
		}, HIGHLIGHT_HOLD_MS);
		const offAt = setTimeout(() => {
			phase = 'off';
		}, HIGHLIGHT_HOLD_MS + HIGHLIGHT_FADE_MS);
		return () => {
			clearTimeout(fadeAt);
			clearTimeout(offAt);
		};
	});
</script>

<table class={['w-max min-w-full border-collapse text-sm', tone]} data-testid={resolvedTestId}>
	<thead>
		<tr class="border-b border-border text-left">
			{#each table.columns as col (col.key)}
				<th class={['px-2 py-2 align-top font-semibold whitespace-nowrap', tone]}>
					{col.title}
				</th>
			{/each}
			<th class={['px-2 py-2 align-top font-semibold whitespace-nowrap', tone]}>
				{m.recap_timestamp()}
			</th>
			<th class={['px-2 py-2 align-top font-semibold whitespace-nowrap', tone]}>
				{m.recap_user()}
			</th>
			{#if showLinksColumn}
				<th class={['px-2 py-2 align-top font-semibold whitespace-nowrap', tone]}>
					{m.recap_links()}
				</th>
			{/if}
		</tr>
	</thead>
	<tbody>
		{#each table.rows as row (row.key)}
			{@const highlighted = recapRowMatchesSubmissionId(row, highlightSubmissionId)}
			{@const emphasize = highlighted && phase === 'on'}
			<tr
				class={['border-b border-border', !keepLastBorder && 'last:border-0']}
				data-just-completed={emphasize ? '1' : undefined}
				data-testid={emphasize || (highlighted && phase === 'fade')
					? 'many-recap-just-completed'
					: undefined}
			>
				{#each table.columns as col (col.key)}
					{@const cell = row.cells[col.key]}
					<td class={['px-2 py-2 font-normal whitespace-nowrap', tone]}>
						{#if typeof cell === 'boolean'}
							{#if cell}
								<Check class="inline-block size-4" aria-label={recapBoolAriaLabel(true)} />
							{:else}
								<X class="inline-block size-4" aria-label={recapBoolAriaLabel(false)} />
							{/if}
						{:else}
							{formatFactValue(cell)}
						{/if}
					</td>
				{/each}
				<td class={['px-2 py-2 font-normal whitespace-nowrap', tone]}>
					{formatSubmissionTimestamp(row.timestamp)}
				</td>
				<td class={['px-2 py-2 font-normal whitespace-nowrap', tone]}>
					{formatSubmissionUser(row)}
				</td>
				{#if showLinksColumn}
					<td class={['px-2 py-2 font-normal whitespace-nowrap', tone]}>
						{#if (row.links?.length ?? 0) > 0}
							<HttpLinkStrip items={row.links ?? []} compact />
						{/if}
					</td>
				{/if}
			</tr>
		{:else}
			<tr
				class={['border-b border-border', !keepLastBorder && 'last:border-0']}
				data-testid="many-recap-empty-row"
			>
				<td class={['px-2 py-2 font-normal whitespace-nowrap', tone]} colspan={colCount}>
					{m.no_data_yet()}
				</td>
			</tr>
		{/each}
	</tbody>
</table>

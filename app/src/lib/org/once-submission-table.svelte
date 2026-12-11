<script lang="ts">
	import Check from '@lucide/svelte/icons/check';
	import X from '@lucide/svelte/icons/x';
	import * as m from '#lib/paraglide/messages.js';

	import HttpLinkStrip from './form/http-link-strip.svelte';
	import {
		formatSubmissionTimestamp,
		formatSubmissionUser
	} from './submission-table.js';
	import type { TaskRecapCol, TaskRecapRow } from './task-recap-port.js';
	import { formatFactValue, recapBoolAriaLabel } from './worklist-overview.js';

	type Props = {
		columns: TaskRecapCol[];
		row: TaskRecapRow;
		'data-testid'?: string;
	};

	let { columns, row, 'data-testid': testId = 'once-submission-table' }: Props =
		$props();

	const timestamp = $derived(formatSubmissionTimestamp(row.timestamp));
	const user = $derived(formatSubmissionUser(row));
</script>

<div class="once-submission-table grid w-max max-w-full gap-3" data-testid={testId}>
	<table class="w-max max-w-full border-collapse text-sm">
		<tbody>
			{#each columns as column (column.key)}
				{@const cell = row.cells[column.key]}
				<tr class="border-b border-border">
					<th class="whitespace-nowrap py-2 pr-6 text-left font-semibold text-foreground">
						{column.title}
					</th>
					<td class="whitespace-nowrap py-2 text-left text-foreground">
						{#if typeof cell === 'boolean'}
							{#if cell}
								<Check
									class="inline-block size-4"
									aria-label={recapBoolAriaLabel(true)}
								/>
							{:else}
								<X
									class="inline-block size-4"
									aria-label={recapBoolAriaLabel(false)}
								/>
							{/if}
						{:else}
							{formatFactValue(cell)}
						{/if}
					</td>
				</tr>
			{/each}
			<tr class="border-b border-border">
				<th class="whitespace-nowrap py-2 pr-6 text-left font-semibold text-foreground">
					{m.recap_timestamp()}
				</th>
				<td class="whitespace-nowrap py-2 text-left text-foreground">{timestamp}</td>
			</tr>
			<tr class="border-b border-border last:border-0">
				<th class="whitespace-nowrap py-2 pr-6 text-left font-semibold text-foreground">
					{m.recap_user()}
				</th>
				<td class="whitespace-nowrap py-2 text-left text-foreground">{user}</td>
			</tr>
		</tbody>
	</table>
	{#if (row.links?.length ?? 0) > 0}
		<HttpLinkStrip items={row.links ?? []} />
	{/if}
</div>

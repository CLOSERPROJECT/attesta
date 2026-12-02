<script lang="ts">
	import HttpLinkStrip from './form/http-link-strip.svelte';
	import {
		formatSubmissionTimestamp,
		formatSubmissionUser
	} from './submission-table.js';
	import type { TaskRecapCol, TaskRecapRow } from './task-recap-port.js';
	import { formatFactValue } from './worklist-overview.js';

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

<div class="once-submission-table" data-testid={testId}>
	<table class="w-max max-w-full border-collapse text-sm">
		<tbody>
			{#each columns as column (column.key)}
				<tr class="border-b border-border">
					<th class="whitespace-nowrap py-2 pr-6 text-left font-semibold text-foreground">
						{column.title}
					</th>
					<td class="whitespace-nowrap py-2 text-left text-foreground">
						{formatFactValue(row.cells[column.key])}
					</td>
				</tr>
			{/each}
			<tr class="border-b border-border">
				<th class="whitespace-nowrap py-2 pr-6 text-left font-semibold text-foreground">
					Timestamp
				</th>
				<td class="whitespace-nowrap py-2 text-left text-foreground">{timestamp}</td>
			</tr>
			<tr class="border-b border-border last:border-0">
				<th class="whitespace-nowrap py-2 pr-6 text-left font-semibold text-foreground">User</th>
				<td class="whitespace-nowrap py-2 text-left text-foreground">{user}</td>
			</tr>
		</tbody>
	</table>
	{#if (row.links?.length ?? 0) > 0}
		<HttpLinkStrip items={row.links ?? []} />
	{/if}
</div>

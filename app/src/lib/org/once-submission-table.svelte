<script lang="ts">
	import * as m from '#lib/paraglide/messages.js';

	import type { FileScope } from './file-value.js';
	import HttpLinkStrip from './form/http-link-strip.svelte';
	import RecapCell from './recap-cell.svelte';
	import { buildRecapOnceView } from './recap-presentation.js';
	import type { TaskRecapCol, TaskRecapRow } from './task-recap-port.js';

	type Props = {
		columns: TaskRecapCol[];
		row: TaskRecapRow;
		fileScope: FileScope;
		'data-testid'?: string;
	};

	let { columns, row, fileScope, 'data-testid': testId }: Props = $props();
	const resolvedTestId = $derived(testId ?? 'once-submission-table');

	const view = $derived(buildRecapOnceView(columns, row));
</script>

<div class="once-submission-table grid grid-cols-1 gap-3" data-testid={resolvedTestId}>
	<table class="w-max max-w-full border-collapse text-sm">
		<tbody>
			{#each view.columns as column, i (column.key)}
				<tr class="border-b border-border">
					<th
						class="py-2 pr-3 text-left align-top font-semibold text-foreground sm:pr-6 sm:whitespace-nowrap"
					>
						{column.title}
					</th>
					<td class="py-2 text-left wrap-anywhere text-foreground">
						<RecapCell cell={view.row.cells[i]!} {fileScope} />
					</td>
				</tr>
			{/each}
			<tr class="border-b border-border">
				<th
					class="py-2 pr-3 text-left align-top font-semibold text-foreground sm:pr-6 sm:whitespace-nowrap"
				>
					{m.recap_timestamp()}
				</th>
				<td class="py-2 text-left wrap-anywhere text-foreground">{view.row.timestamp}</td>
			</tr>
			<tr class="border-b border-border last:border-0">
				<th
					class="py-2 pr-3 text-left align-top font-semibold text-foreground sm:pr-6 sm:whitespace-nowrap"
				>
					{m.recap_user()}
				</th>
				<td class="py-2 text-left wrap-anywhere text-foreground">{view.row.user}</td>
			</tr>
		</tbody>
	</table>
	{#if view.row.links.length > 0}
		<HttpLinkStrip items={view.row.links} />
	{/if}
</div>

<script lang="ts">
	import Inbox from '@lucide/svelte/icons/inbox';
	import * as m from '#lib/paraglide/messages.js';

	import ManySubmissionsTable from '../many-submissions-table.svelte';
	import { EMPTY_TASK_RECAP_TABLE } from '../task-recap-port.js';
	import { taskAddressKey, type TaskAddress } from '../task-address.js';
	import { boardJustCompleted } from './board-just-completed.svelte.js';
	import { boardRecapCache } from './board-recap-cache.svelte.js';
	import { pinSubmissionIdForAddress } from './just-completed-recap-row.js';
	import { manyRecapPaint } from './many-recap-paint.js';

	type Props = {
		address: TaskAddress;
		/** Known N=0 — show empty without requiring a cache fetch. */
		empty?: boolean;
		'data-testid'?: string;
	};

	let {
		address,
		empty = false,
		'data-testid': testId = 'board-many-recap'
	}: Props = $props();

	const entry = $derived.by(() => {
		void boardRecapCache.entries;
		return boardRecapCache.get(taskAddressKey(address));
	});

	const paint = $derived(
		manyRecapPaint(
			empty,
			entry ? { status: entry.status, rowCount: entry.table.rows.length } : null
		)
	);

	const highlightSubmissionId = $derived.by(() =>
		pinSubmissionIdForAddress(boardJustCompleted.get(), address)
	);
</script>

<div class="min-w-0" data-testid={testId}>
	{#if paint === 'forced-empty'}
		<div
			class="flex items-center justify-center gap-2 rounded-md bg-muted/60 px-3 py-3 text-muted-foreground"
			data-testid="many-recap-empty"
		>
			<Inbox class="size-4 shrink-0" aria-hidden="true" />
			<p class="m-0 text-sm">{m.no_data_yet()}</p>
		</div>
	{:else if paint === 'loading-table'}
		<ManySubmissionsTable
			table={entry?.table ?? EMPTY_TASK_RECAP_TABLE}
			loading={true}
			{highlightSubmissionId}
		/>
	{:else if paint === 'error'}
		<p class="text-sm text-red-700" role="alert" data-testid="many-recap-error">
			{entry?.error ?? m.could_not_load_recap()}
		</p>
	{:else if entry}
		<ManySubmissionsTable table={entry.table} {highlightSubmissionId} />
	{/if}
</div>

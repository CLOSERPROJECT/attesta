<script lang="ts">
	import * as m from '#lib/paraglide/messages.js';

	import OnceSubmissionTable from '../once-submission-table.svelte';
	import { taskAddressKey, type TaskAddress } from '../task-address.js';
	import { getTimelineRecapCache } from './timeline-recap-cache.svelte.js';

	type Props = {
		address: TaskAddress;
		/** Shown for a recap with no rows, which otherwise paints nothing. */
		emptyText?: string;
		'data-testid'?: string;
	};

	let { address, emptyText, 'data-testid': testId }: Props = $props();

	const recapCache = getTimelineRecapCache();

	const entry = $derived.by(() => {
		void recapCache.entries;
		return recapCache.get(taskAddressKey(address));
	});
</script>

{#if !entry || entry.status === 'idle' || entry.status === 'loading'}
	<p class="text-sm text-muted-foreground" data-testid="once-recap-loading">{m.loading_recap()}</p>
{:else if entry.status === 'error'}
	<p class="text-sm text-destructive" role="alert" data-testid="once-recap-error">
		{entry.error ?? m.could_not_load_recap()}
	</p>
{:else if entry.table.rows.length > 0}
	<OnceSubmissionTable
		columns={entry.table.columns}
		row={entry.table.rows[0]}
		fileScope={address}
		data-testid={testId}
	/>
{:else if emptyText}
	<p class="m-0 px-3 pb-3 text-sm text-muted-foreground">{emptyText}</p>
{/if}

<script lang="ts">
	import * as m from '#lib/paraglide/messages.js';

	import ManySubmissionsTable from '../many-submissions-table.svelte';
	import RecapGroupTabs from '../recap-group-tabs.svelte';
	import RecapPager from '../recap-pager.svelte';
	import { taskAddressKey, type TaskAddress } from '../task-address.js';
	import { timelineJustCompleted } from './timeline-just-completed.svelte.js';
	import { getTimelineRecapCache } from './timeline-recap-cache.svelte.js';
	import { pinSubmissionIdForAddress } from './just-completed-recap-row.js';
	import { manyRecapPaint } from './many-recap-paint.js';
	import ManyRecapStatus from './many-recap-status.svelte';

	type Props = {
		address: TaskAddress;
		/** Known N=0 — show empty without requiring a cache fetch. */
		empty?: boolean;
		/**
		 * Composer open / form to work: muted text (and shell unless `shell` overrides).
		 * When false (Done-band only, leaf done): normal table chrome.
		 */
		muted?: boolean;
		/**
		 * Draw the muted bg/pad shell. Defaults to `muted`. Set false when a parent
		 * (e.g. Done(N) collapsible) already owns the framed shell.
		 */
		shell?: boolean;
		'data-testid'?: string;
	};

	let { address, empty = false, muted = false, shell, 'data-testid': testId }: Props = $props();
	const resolvedTestId = $derived(testId ?? 'board-many-recap');

	const showShell = $derived(shell ?? muted);
	const recapCache = getTimelineRecapCache();

	const key = $derived(taskAddressKey(address));
	const entry = $derived.by(() => {
		void recapCache.entries;
		return recapCache.get(key);
	});

	const paint = $derived(
		manyRecapPaint(
			empty,
			entry ? { status: entry.status, rowCount: entry.table?.total ?? 0 } : null
		)
	);

	const highlightSubmissionId = $derived.by(() =>
		pinSubmissionIdForAddress(timelineJustCompleted.get(), address)
	);

	const softBusy = $derived(
		entry?.pendingOffset != null || entry?.pendingGroup != null
	);

	const activeGroup = $derived(entry?.pendingGroup ?? entry?.table.group ?? '');

	function showPage(offset: number) {
		void recapCache.showPage(address, offset);
	}

	function showGroup(group: string) {
		void recapCache.showGroup(address, group);
	}
</script>

<div
	class={[
		'board-many-recap min-w-0',
		showShell && 'many-recap-muted-shell rounded-md bg-muted/60 p-3 text-muted-foreground'
	]}
	data-testid={resolvedTestId}
	data-muted={muted ? '1' : '0'}
	data-shell={showShell ? '1' : '0'}
>
	{#if paint === 'forced-empty'}
		<ManyRecapStatus variant="empty" message={m.no_data_yet()} />
	{:else if paint === 'loading-table'}
		<ManyRecapStatus variant="loading" message={m.loading_recap()} {muted} />
	{:else if paint === 'error'}
		<ManyRecapStatus variant="error" message={entry?.error ?? m.could_not_load_recap()} />
	{:else if entry}
		{#if entry.table.groups && entry.table.groups.length > 0}
			<RecapGroupTabs
				groups={entry.table.groups}
				group={activeGroup}
				busy={softBusy}
				{muted}
				onGroupChange={showGroup}
			/>
		{/if}
		<div class="many-recap-table-scroll min-w-0 overflow-x-auto">
			<ManySubmissionsTable
				table={entry.table}
				{muted}
				{highlightSubmissionId}
				onHighlightWash={() => void recapCache.showFirstPage(address)}
			/>
		</div>
		<RecapPager
			total={entry.table.total}
			offset={entry.table.offset}
			busy={softBusy}
			{muted}
			onPageChange={showPage}
		/>
	{/if}
</div>

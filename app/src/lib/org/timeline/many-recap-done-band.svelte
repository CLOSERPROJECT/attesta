<script lang="ts">
	import Check from '@lucide/svelte/icons/check';
	import * as m from '#lib/paraglide/messages.js';
	import * as Collapsible from '#lib/shadcn/ui/collapsible/index.js';

	import { taskAddressKey, type TaskAddress } from '../task-address.js';
	import { getTimelineRecapCache } from './timeline-recap-cache.svelte.js';
	import TimelineManyRecap from './timeline-many-recap.svelte';

	type Props = {
		address: TaskAddress;
		/** Composer visible — muted shell + Done(N) collapsible when rows exist. */
		formActive?: boolean;
		/** Open Done(N) when this turns true (peer first submission); user can still collapse. */
		expandDone?: boolean;
		bandTestId?: string;
		recapTestId?: string;
	};

	let {
		address,
		formActive = false,
		expandDone = false,
		bandTestId = 'embed-many-recap-band',
		recapTestId = 'embed-many-recap'
	}: Props = $props();

	const recapCache = getTimelineRecapCache();

	const rowCount = $derived.by(() => {
		void recapCache.entries;
		return recapCache.get(taskAddressKey(address))?.table.rows.length ?? 0;
	});

	const collapseDone = $derived(formActive && rowCount > 0);

	/**
	 * Writable derived: force-open only when expandDone and Recap rows exist
	 * (peer land can set expand before recap catch-up). User toggles override until it changes.
	 */
	let doneOpen = $derived(expandDone && rowCount > 0);
</script>

<section
	class="embed-many-recap-band grid min-w-0 gap-2 bg-transparent"
	data-testid={bandTestId}
	data-form-active={formActive ? '1' : '0'}
	aria-label={m.embed_many_already_registered()}
>
	{#if collapseDone}
		<Collapsible.Root
			bind:open={doneOpen}
			class="many-recap-done-collapse many-recap-muted-shell group grid min-w-0 gap-0 overflow-hidden rounded-md border border-border bg-muted/60 p-0"
		>
			<Collapsible.Trigger
				class="many-recap-done-collapse-trigger box-border min-h-11 w-full items-center rounded-none bg-transparent py-2 text-sm font-semibold text-foreground hover:no-underline"
				data-testid="embed-many-done-count"
			>
				<span class="flex items-center gap-1.5">
					<Check class="size-3.5 shrink-0" strokeWidth={2.5} aria-hidden="true" />
					{m.embed_many_done_count({ count: rowCount })}
				</span>
			</Collapsible.Trigger>
			<Collapsible.Content class="many-recap-done-collapse-content min-w-0 px-0 pt-0">
				<TimelineManyRecap
					{address}
					empty={false}
					muted={true}
					shell={false}
					data-testid={recapTestId}
				/>
			</Collapsible.Content>
		</Collapsible.Root>
	{:else}
		<TimelineManyRecap {address} empty={false} muted={formActive} data-testid={recapTestId} />
	{/if}
</section>

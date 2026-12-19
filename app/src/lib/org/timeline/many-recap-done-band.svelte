<script lang="ts">
	import Check from '@lucide/svelte/icons/check';
	import * as m from '#lib/paraglide/messages.js';
	import * as Collapsible from '#lib/shadcn/ui/collapsible/index.js';

	import { taskAddressKey, type TaskAddress } from '../task-address.js';
	import { getTimelineRecapCache } from './timeline-recap-cache.svelte.js';
	import TimelineManyRecap from './timeline-many-recap.svelte';

	type Props = {
		address: TaskAddress;
		/** Muted shell + Done(N) collapsible while the live form is up and rows exist. */
		composerVisible?: boolean;
		bandTestId?: string;
		recapTestId?: string;
	};

	let {
		address,
		composerVisible = false,
		bandTestId = 'embed-many-recap-band',
		recapTestId = 'embed-many-recap'
	}: Props = $props();

	const recapCache = getTimelineRecapCache();

	const rowCount = $derived.by(() => {
		void recapCache.entries;
		return recapCache.get(taskAddressKey(address))?.table.total ?? 0;
	});

	// Open by default; the band outlives Scope switches, so a user's close sticks for this panel.
	let doneOpen = $state(true);

	const collapseDone = $derived(composerVisible && rowCount > 0);
</script>

<section
	class="embed-many-recap-band grid min-w-0 gap-2 bg-transparent"
	data-testid={bandTestId}
	data-composer-visible={composerVisible ? '1' : '0'}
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
		<TimelineManyRecap {address} empty={false} muted={composerVisible} data-testid={recapTestId} />
	{/if}
</section>

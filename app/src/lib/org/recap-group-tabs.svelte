<script lang="ts">
	import * as Tabs from '#lib/shadcn/ui/tabs/index.js';

	import type { TaskRecapGroup } from './task-recap-port.js';

	/** UI sentinel — bits-ui Tabs treat "" as unset. */
	const EMPTY_TAB = '__empty__';

	type Props = {
		groups: TaskRecapGroup[];
		/** Active groupBy raw key (may be ""). */
		group: string;
		busy?: boolean;
		muted?: boolean;
		onGroupChange: (group: string) => void;
	};

	let { groups, group, busy = false, muted = false, onGroupChange }: Props = $props();

	const value = $derived(group === '' ? EMPTY_TAB : group);

	function fromTabValue(v: string): string {
		return v === EMPTY_TAB ? '' : v;
	}
</script>

{#if groups.length > 0}
	<Tabs.Root
		{value}
		onValueChange={(v) => {
			if (v == null || busy) return;
			onGroupChange(fromTabValue(v));
		}}
		class={['recap-group-tabs mb-2', muted && 'text-muted-foreground']}
		data-testid="recap-group-tabs"
		aria-busy={busy}
	>
		<Tabs.List variant="line" class="w-full min-w-0 justify-start overflow-x-auto">
			{#each groups as g (g.key)}
				<Tabs.Trigger
					value={g.key === '' ? EMPTY_TAB : g.key}
					disabled={busy}
					data-testid="recap-group-tab"
					data-group-key={g.key}
				>
					{g.label}
				</Tabs.Trigger>
			{/each}
		</Tabs.List>
	</Tabs.Root>
{/if}

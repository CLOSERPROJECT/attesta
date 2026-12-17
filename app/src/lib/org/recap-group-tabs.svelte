<script lang="ts">
	import { Button } from '#lib/shadcn/ui/button/index.js';

	import type { TaskRecapGroup } from './task-recap-port.js';

	type Props = {
		groups: TaskRecapGroup[];
		/** Active groupBy raw key (may be ""). */
		group: string;
		busy?: boolean;
		muted?: boolean;
		onGroupChange: (group: string) => void;
	};

	let { groups, group, busy = false, muted = false, onGroupChange }: Props = $props();
</script>

{#if groups.length > 0}
	<nav
		class={[
			'recap-group-tabs mb-2 flex min-w-0 flex-wrap items-center gap-2',
			muted ? 'text-muted-foreground' : 'text-foreground'
		]}
		data-testid="recap-group-tabs"
		aria-busy={busy}
	>
		{#each groups as g (g.key)}
			{@const selected = g.key === group}
			<Button
				type="button"
				variant={selected ? 'default' : 'outline'}
				size="sm"
				disabled={busy}
				aria-pressed={selected}
				data-testid="recap-group-tab"
				data-group-key={g.key}
				onclick={() => {
					if (busy || selected) return;
					onGroupChange(g.key);
				}}
			>
				{g.label} ({g.count})
			</Button>
		{/each}
	</nav>
{/if}

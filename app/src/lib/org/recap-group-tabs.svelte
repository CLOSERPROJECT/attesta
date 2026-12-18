<script lang="ts">
	import { Button } from '#lib/shadcn/ui/button/index.js';

	import type { TaskRecapGroup } from './task-recap-port.js';
	import { isRolePaletteName } from './role-palette-name.js';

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
			{@const palette = g.palette && isRolePaletteName(g.palette) ? g.palette : undefined}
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
				<span class="inline-flex items-center gap-1.5">
					{#if palette}
						<span class="role-chroma-swatch" data-role-palette={palette} aria-hidden="true"></span>
					{/if}
					<span>{g.label} ({g.count})</span>
				</span>
			</Button>
		{/each}
	</nav>
{/if}

<script lang="ts">
	import { Button } from '#lib/shadcn/ui/button/index.js';

	import { isRolePaletteName } from './role-palette-name.js';
	import type { ScopeTabOption } from './scope-options.js';

	type Props = {
		options: ScopeTabOption[];
		active: string;
		busy?: boolean;
		onChange: (key: string) => void;
	};

	let { options, active, busy = false, onChange }: Props = $props();
</script>

{#if options.length > 0}
	<nav
		class="scope-tabs flex min-w-0 flex-wrap items-center gap-2 text-foreground"
		data-testid="scope-tabs"
		aria-busy={busy}
	>
		{#each options as opt (opt.key)}
			{@const selected = opt.key === active}
			{@const palette = opt.palette && isRolePaletteName(opt.palette) ? opt.palette : undefined}
			<Button
				type="button"
				variant="outline"
				size="sm"
				class={[
					selected &&
						'border-primary bg-primary/10 text-foreground hover:bg-primary/15 dark:border-primary dark:bg-primary/10'
				]}
				disabled={busy}
				aria-pressed={selected}
				data-testid="scope-tab"
				data-scope-key={opt.key}
				onclick={() => {
					if (busy || selected) return;
					onChange(opt.key);
				}}
			>
				<span class="inline-flex items-center gap-1.5">
					{#if palette}
						<span class="role-chroma-swatch" data-role-palette={palette} aria-hidden="true"></span>
					{/if}
					<span>{opt.count === undefined ? opt.label : `${opt.label} (${opt.count})`}</span>
				</span>
			</Button>
		{/each}
	</nav>
{/if}

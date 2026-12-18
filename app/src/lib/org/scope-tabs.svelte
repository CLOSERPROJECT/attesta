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

	const tabLabel = (opt: ScopeTabOption) =>
		opt.count === undefined ? opt.label : `${opt.label} (${opt.count})`;

	let { options, active, busy = false, onChange }: Props = $props();
</script>

{#if options.length > 0}
	<nav
		class="scope-tabs grid min-w-0 grid-cols-3 gap-2 text-foreground"
		data-testid="scope-tabs"
		aria-busy={busy}
	>
		{#each options as opt (opt.key)}
			{@const selected = opt.key === active}
			{@const label = tabLabel(opt)}
			{@const palette = opt.palette && isRolePaletteName(opt.palette) ? opt.palette : undefined}
			<Button
				type="button"
				variant="outline"
				size="sm"
				class={[
					'h-11 min-w-0 justify-start px-3',
					selected &&
						'border-primary bg-primary/10 text-foreground hover:bg-primary/15 dark:border-primary dark:bg-primary/10'
				]}
				disabled={busy}
				aria-pressed={selected}
				title={label}
				data-testid="scope-tab"
				data-scope-key={opt.key}
				onclick={() => {
					if (busy || selected) return;
					onChange(opt.key);
				}}
			>
				<span class="flex w-full min-w-0 items-center gap-1.5">
					{#if palette}
						<span class="role-chroma-swatch" data-role-palette={palette} aria-hidden="true"></span>
					{/if}
					<span class="min-w-0 flex-1 truncate text-left">{opt.label}</span>
					{#if opt.count !== undefined}
						<span
							class="inline-flex h-5 min-w-5 shrink-0 items-center justify-center rounded-full bg-foreground/10 px-1.5 text-xs tabular-nums"
							>{opt.count}</span
						>
					{/if}
				</span>
			</Button>
		{/each}
	</nav>
{/if}

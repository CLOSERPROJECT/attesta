<script lang="ts">
	import Check from '@lucide/svelte/icons/check';
	import X from '@lucide/svelte/icons/x';

	import type { RecapCellPresentation } from './recap-presentation.js';
	import { recapBoolAriaLabel } from './worklist-overview.js';

	type Props = {
		cell: RecapCellPresentation;
	};

	let { cell }: Props = $props();
</script>

{#if cell.mode === 'check'}
	{#if cell.show}
		<Check class="inline-block size-4" aria-label={recapBoolAriaLabel(true)} />
	{/if}
{:else if cell.mode === 'boolean'}
	{#if cell.value}
		<Check class="inline-block size-4" aria-label={recapBoolAriaLabel(true)} />
	{:else}
		<X class="inline-block size-4" aria-label={recapBoolAriaLabel(false)} />
	{/if}
{:else}
	{cell.text}
{/if}

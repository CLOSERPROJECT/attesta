<script lang="ts">
	import Check from '@lucide/svelte/icons/check';
	import X from '@lucide/svelte/icons/x';

	import { formatFactValue, recapBoolAriaLabel } from './worklist-overview.js';

	type Props = {
		value: unknown;
		/** Column presentation hint (`check` → hide false/absent). */
		format?: string;
	};

	let { value, format }: Props = $props();

	const checkOnly = $derived(format === 'check');
</script>

{#if checkOnly}
	{#if value === true}
		<Check class="inline-block size-4" aria-label={recapBoolAriaLabel(true)} />
	{/if}
{:else if typeof value === 'boolean'}
	{#if value}
		<Check class="inline-block size-4" aria-label={recapBoolAriaLabel(true)} />
	{:else}
		<X class="inline-block size-4" aria-label={recapBoolAriaLabel(false)} />
	{/if}
{:else}
	{formatFactValue(value)}
{/if}

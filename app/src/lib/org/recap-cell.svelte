<script lang="ts">
	import Check from '@lucide/svelte/icons/check';
	import X from '@lucide/svelte/icons/x';

	import * as m from '#lib/paraglide/messages.js';

	import { fileHref, formatFileSize, type FileScope } from './file-value.js';
	import RecapCell from './recap-cell.svelte';
	import type { RecapCellPresentation } from './recap-presentation.js';
	import { recapBoolAriaLabel } from './worklist-overview.js';

	type Props = {
		cell: RecapCellPresentation;
		fileScope: FileScope;
	};

	let { cell, fileScope }: Props = $props();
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
{:else if cell.mode === 'files'}
	<ul class="m-0 grid max-w-80 list-none gap-1 p-0 whitespace-normal">
		{#each cell.files as file (file.fileId)}
			<li class="wrap-anywhere">
				<!-- Served by Go, outside the SPA router. -->
				<!-- eslint-disable svelte/no-navigation-without-resolve -->
				<a
					href={fileHref(file, fileScope)}
					target="_blank"
					rel="noreferrer"
					class="text-primary underline underline-offset-4"
					data-testid="recap-file"
				>
					{file.name}<span class="sr-only"> ({m.file_opens_in_new_tab()})</span></a
				>
				<!-- eslint-enable svelte/no-navigation-without-resolve -->
				<span class="whitespace-nowrap">{formatFileSize(file.size)}</span>
			</li>
		{/each}
	</ul>
{:else if cell.mode === 'records'}
	<ul class="m-0 grid list-none gap-2 p-0">
		{#each cell.records as record, i (i)}
			<li>
				<dl class="m-0 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1">
					{#each record as { name, label, cell: part } (name)}
						<dt>{label}</dt>
						<dd class="m-0"><RecapCell cell={part} {fileScope} /></dd>
					{/each}
				</dl>
			</li>
		{/each}
	</ul>
{:else}
	{cell.text}
{/if}

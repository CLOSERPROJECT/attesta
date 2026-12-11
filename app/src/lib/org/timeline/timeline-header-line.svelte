<script lang="ts">
	import type { Snippet } from 'svelte';

	type Props = {
		/** Stable id for aria / heading target. */
		titleId?: string;
		title: string;
		/** Hierarchical outline mark: 2, 2A, 2A.1 */
		mark: string;
		/** Trailing status chip (tasks). */
		trail?: Snippet;
	};

	let { titleId, title, mark, trail }: Props = $props();
</script>

<span class="timeline-header-line flex min-w-0 flex-1 items-center gap-2 font-sans">
	<span
		class="timeline-header-index shrink-0 text-sm leading-tight font-medium text-secondary-foreground tabular-nums"
		>{mark}</span
	>
	<span
		class="timeline-header-title min-w-0 flex-1 truncate text-sm leading-tight font-semibold text-foreground"
		id={titleId}>{title}</span
	>
	{#if trail}
		<span class="timeline-header-trail mr-2 ml-auto inline-flex shrink-0 items-center gap-1.5">
			{@render trail()}
		</span>
	{/if}
</span>

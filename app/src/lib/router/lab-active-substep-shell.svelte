<script lang="ts">
	import type { Snippet } from 'svelte';

	import TimelineHeaderLine from '../org/timeline/timeline-header-line.svelte';
	import { streamStatusLabel } from '../org/timeline/stream-status-label.js';

	type Props = {
		/** Fake nest mark, e.g. 1.1 */
		mark?: string;
		title?: string;
		/** Composer open on the embed (matches Done-band formActive chrome). */
		composerOpen?: boolean;
		children: Snippet;
	};

	let {
		mark = '1.1',
		title = 'Lab substep',
		composerOpen = false,
		children
	}: Props = $props();

	const status = 'available';
	const statusChipLabel = streamStatusLabel(status);
</script>

{#snippet trail()}
	<span class="status" data-status={status} aria-label={statusChipLabel}>{statusChipLabel}</span>
{/snippet}

<div
	class={[
		'substep',
		'substep-available',
		'relative',
		'w-full',
		'min-w-0',
		'focus-visible:outline',
		'focus-visible:outline-2',
		'focus-visible:outline-offset-2',
		'focus-visible:outline-primary'
	]}
	data-nest="substep"
	data-status={status}
	data-state="open"
	data-org-actionable="true"
	data-testid="lab-active-substep-shell"
>
	<div
		class="substep-accordion js-process-substep-panel substep-embed-host group grid w-full min-w-0 gap-0"
		data-state="open"
		data-testid="actionable-embed"
	>
		<div
			class="substep-accordion-summary substep-card-link relative box-border flex min-h-11 min-w-0 max-w-full w-full items-center gap-2 rounded-none py-2 pl-[var(--org-pad-l)] pr-[calc(var(--org-chevron-pad)+var(--org-chevron-slot))]"
		>
			<TimelineHeaderLine {mark} {title} {trail} />
		</div>
		<div class="min-w-0">
			<div
				class="substep-embed"
				data-composer={composerOpen ? 'open' : 'closed'}
				data-open="1"
			>
				<div
					class="substep-org-body grid w-full min-w-0 gap-11"
					data-testid="embed-panel-body"
				>
					{@render children()}
				</div>
			</div>
		</div>
	</div>
</div>

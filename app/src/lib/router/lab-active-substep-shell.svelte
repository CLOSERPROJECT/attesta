<script lang="ts">
	import type { Snippet } from 'svelte';

	import TimelineHeaderLine from '../org/timeline/timeline-header-line.svelte';
	import { nestChromeAttrs } from '../org/timeline/timeline-chrome.js';
	import { streamStatusLabel } from '../org/timeline/stream-status-label.js';

	type Props = {
		/** Fake nest mark, e.g. 1.1 */
		mark?: string;
		title?: string;
		/** Composer open on the embed (matches Done-band composerVisible chrome). */
		composerOpen?: boolean;
		children: Snippet;
	};

	let { mark = '1.1', title = 'Lab substep', composerOpen = false, children }: Props = $props();

	const status = 'todo';
	const statusChipLabel = streamStatusLabel(status);
	const chrome = nestChromeAttrs({
		nest: 'substep',
		status,
		open: true,
		pageActNowOpen: false,
		containsOpenActNow: false,
		archive: false
	});
</script>

{#snippet trail()}
	<span class="status" data-status={status} aria-label={statusChipLabel}>{statusChipLabel}</span>
{/snippet}

<div
	class={[
		'substep',
		'relative',
		'w-full',
		'min-w-0',
		'focus-visible:outline',
		'focus-visible:outline-2',
		'focus-visible:outline-offset-2',
		'focus-visible:outline-primary'
	]}
	{...chrome}
	data-org-actionable="true"
	data-testid="lab-active-substep-shell"
>
	<div
		class="substep-accordion js-process-substep-panel substep-embed-host group grid w-full min-w-0 gap-0"
		data-state="open"
		data-testid="actionable-embed"
	>
		<div
			class="timeline-nest-header substep-accordion-summary substep-card-link relative box-border flex min-h-11 w-full max-w-full min-w-0 items-center gap-2 rounded-none py-2 pr-[calc(var(--org-chevron-pad)+var(--org-chevron-slot))] pl-[var(--org-pad-l)]"
		>
			<TimelineHeaderLine {mark} {title} {trail} />
		</div>
		<div class="min-w-0">
			<div class="substep-embed" data-composer={composerOpen ? 'open' : 'closed'} data-open="1">
				<div class="substep-org-body grid w-full min-w-0 gap-11" data-testid="embed-panel-body">
					{@render children()}
				</div>
			</div>
		</div>
	</div>
</div>

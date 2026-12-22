<script lang="ts">
	import { Button } from '#lib/shadcn/ui/button/index.js';
	import * as m from '#lib/paraglide/messages.js';

	import { isHeldForm, type TimelineFormEntry } from './timeline-form-cache.svelte.js';

	type Props = {
		entry: Pick<TimelineFormEntry, 'stale' | 'refreshFailed' | 'unsubmittable'>;
		draftDirty: boolean;
		onAccept: () => void;
	};

	let { entry, draftDirty, onAccept }: Props = $props();

	const held = $derived(isHeldForm(entry));
	const reason = $derived(
		entry.unsubmittable
			? m.embed_unsubmittable_notice()
			: entry.refreshFailed
				? m.embed_refresh_failed_notice()
				: m.embed_stale_notice()
	);
</script>

<!-- Sticky: the operator may be typing far below the top of a long form. -->
<div
	class={held
		? 'sticky top-2 z-10 mb-3 flex flex-wrap items-center justify-between gap-2 rounded-md border border-border bg-muted px-3 py-2 text-sm'
		: undefined}
	data-testid={held ? 'embed-stale-notice' : undefined}
>
	<!-- Mounted before it has text: screen readers announce changes to a region, not its arrival. -->
	<span class={held ? 'min-w-0 flex-1 basis-60' : undefined} role="status">
		{#if held}
			{reason}
			{#if draftDirty}
				{m.embed_stale_discards()}
			{/if}
		{/if}
	</span>
	{#if held}
		<Button
			type="button"
			variant="outline"
			size="sm"
			data-testid="embed-stale-reload"
			onclick={onAccept}
		>
			{m.embed_stale_reload()}
		</Button>
	{/if}
</div>

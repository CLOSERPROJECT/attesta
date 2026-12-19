<script lang="ts">
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import * as m from '#lib/paraglide/messages.js';
	import { Button } from '#lib/shadcn/ui/button/index.js';

	import { recapPager } from './recap-pager.js';

	type Props = {
		total: number;
		offset: number;
		limit: number;
		/** A page fetch is in flight; step buttons wait for it. */
		busy?: boolean;
		/** Same tone as the ManySubmissionsTable above it. */
		muted?: boolean;
		onPageChange: (offset: number) => void;
	};

	let { total, offset, limit, busy = false, muted = false, onPageChange }: Props = $props();

	const pager = $derived(recapPager({ total, offset, limit }));
</script>

{#if pager}
	<nav
		class={[
			'recap-pager flex items-center justify-end gap-4 pt-2 text-xs',
			muted ? 'text-muted-foreground' : 'text-foreground'
		]}
		aria-label={m.recap_pagination()}
		aria-busy={busy}
		data-testid="recap-pager"
	>
		<span aria-live="polite" data-testid="recap-pager-status">
			{m.recap_page_status({ page: pager.page, pageCount: pager.pageCount })}
		</span>
		<div class="flex items-center gap-2">
			<Button
				variant="outline"
				size="icon-sm"
				aria-label={m.recap_page_prev()}
				disabled={busy || pager.prevOffset === null}
				onclick={() => pager.prevOffset !== null && onPageChange(pager.prevOffset)}
				data-testid="recap-pager-prev"
			>
				<ChevronLeft aria-hidden="true" />
			</Button>
			<Button
				variant="outline"
				size="icon-sm"
				aria-label={m.recap_page_next()}
				disabled={busy || pager.nextOffset === null}
				onclick={() => pager.nextOffset !== null && onPageChange(pager.nextOffset)}
				data-testid="recap-pager-next"
			>
				<ChevronRight aria-hidden="true" />
			</Button>
		</div>
	</nav>
{/if}

<script lang="ts">
	import XIcon from '@lucide/svelte/icons/x';
	import { Button } from '#lib/shadcn/ui/button/index.js';
	import * as m from '#lib/paraglide/messages.js';

	import type { TimelineView } from '../timeline/types.js';
	import {
		getBoardNavStack,
		type NavEffect,
		type NavFrame
	} from './board-nav-stack.svelte.js';
	import type { VisibleStep } from './board-timeline-model.svelte.js';
	import { frameTitle } from './board-nav-title.js';

	type Props = {
		view: TimelineView;
		visibleSteps: VisibleStep[];
		applyEffects: (effects: NavEffect[]) => void;
	};

	let { view, visibleSteps, applyEffects }: Props = $props();

	const nav = getBoardNavStack();

	function titleFor(frame: NavFrame) {
		return frameTitle(frame, view, visibleSteps);
	}

	function closeAt(index: number) {
		const isTop = index === nav.bars.length - 1;
		const result = isTop
			? nav.dispatch({ type: 'pop' })
			: nav.dispatch({ type: 'popTo', index: index - 1 });
		applyEffects(result.effects);
	}
</script>

{#if nav.bars.length > 0}
	<ol class="board-nav-bars" data-testid="board-nav-bars">
		{#each nav.bars as frame, index (index)}
			{@const t = titleFor(frame)}
			<li class="board-nav-bar" data-testid="board-nav-bar" data-frame-kind={frame.kind}>
				<span class="timeline-header-line min-w-0 flex-1">
					{#if t.mark}
						<span class="timeline-header-index">{t.mark}</span>
					{/if}
					<span class="timeline-header-title">{t.title}</span>
				</span>
				<Button
					type="button"
					variant="outline"
					size="icon"
					class="board-nav-bar-close shrink-0 size-8 shadow-none"
					aria-label={m.board_nav_close_frame()}
					data-testid="board-nav-bar-close"
					onclick={() => closeAt(index)}
				>
					<XIcon class="size-4" />
				</Button>
			</li>
		{/each}
	</ol>
{/if}

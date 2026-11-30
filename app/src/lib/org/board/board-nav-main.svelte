<script lang="ts">
	import { Button } from '#lib/shadcn/ui/button/index.js';

	import type { CommitOutcome } from '../commit-port.js';
	import { displayStepTitle } from '../timeline/outline-label.js';
	import type { TimelineView } from '../timeline/types.js';
	import { taskAddressKey, type TaskAddress } from '../task-address.js';
	import { parseTaskHref } from './board-url.js';
	import {
		getBoardNavStack,
		type NavEffect
	} from './board-nav-stack.svelte.js';
	import type { BoardFormEntry } from './board-form-cache.svelte.js';
	import type { VisibleStep } from './board-timeline-model.svelte.js';
	import {
		findVisibleStep,
		findVisibleSub,
		frameTitle
	} from './board-nav-title.js';
	import EmbeddedTaskPanel from './embedded-task-panel.svelte';

	type Props = {
		view: TimelineView;
		visibleSteps: VisibleStep[];
		applyEffects: (effects: NavEffect[]) => void;
		getEntry: (addr: TaskAddress) => BoardFormEntry | undefined;
		confirmRecapFor: (addr: TaskAddress) => boolean;
		onCommitted: (addr: TaskAddress, outcome: CommitOutcome) => void;
		onAcceptStale: (addr: TaskAddress) => void;
		onFocus: (addr: TaskAddress) => void;
	};

	let {
		view,
		visibleSteps,
		applyEffects,
		getEntry,
		confirmRecapFor,
		onCommitted,
		onAcceptStale,
		onFocus
	}: Props = $props();

	const nav = getBoardNavStack();

	const main = $derived(nav.main);

	const stepProjection = $derived(
		main !== 'stream' && main.kind === 'step'
			? findVisibleStep(visibleSteps, main.stepId)
			: main !== 'stream' && main.kind === 'row'
				? findVisibleStep(visibleSteps, main.stepId)
				: null
	);

	const rowProjection = $derived(
		main !== 'stream' && main.kind === 'row' && stepProjection?.rows
			? stepProjection.rows.find((r) => r.row.id === main.rowId) ?? null
			: null
	);

	const taskVisible = $derived(
		main !== 'stream' && main.kind === 'task'
			? findVisibleSub(visibleSteps, main.address)
			: null
	);

	function syncNavCtx() {
		nav.setView(view);
		nav.setVisibleSteps(visibleSteps);
	}

	function pushStep(stepId: string) {
		syncNavCtx();
		applyEffects(nav.dispatch({ type: 'push', frame: { kind: 'step', stepId } }).effects);
	}

	function pushRow(stepId: string, rowId: string) {
		syncNavCtx();
		applyEffects(
			nav.dispatch({ type: 'push', frame: { kind: 'row', stepId, rowId } }).effects
		);
	}

	function pushTask(address: TaskAddress) {
		syncNavCtx();
		applyEffects(
			nav.dispatch({ type: 'push', frame: { kind: 'task', address } }).effects
		);
	}
</script>

<div class="board-nav-main" data-testid="board-nav-main" data-main-kind={main === 'stream' ? 'stream' : main.kind}>
	{#if main === 'stream'}
		<ul class="board-nav-list" data-testid="board-nav-step-list">
			{#each visibleSteps as vs (vs.step.stepId)}
				<li>
					<Button
						type="button"
						variant="outline"
						class="board-nav-list-btn h-auto w-full justify-start gap-2 px-3 py-2"
						data-testid="board-nav-step"
						onclick={() => pushStep(vs.step.stepId)}
					>
						<span class="timeline-header-line min-w-0">
							<span class="timeline-header-index">{vs.mark}</span>
							<span class="timeline-header-title">{displayStepTitle(vs.step.title)}</span>
						</span>
					</Button>
				</li>
			{/each}
		</ul>
	{:else if main.kind === 'step' && stepProjection}
		{#if stepProjection.rows && stepProjection.rows.length > 0}
			<ul class="board-nav-list" data-testid="board-nav-row-list">
				{#each stepProjection.rows as entry (entry.row.id)}
					<li>
						<Button
							type="button"
							variant="outline"
							class="board-nav-list-btn h-auto w-full justify-start gap-2 px-3 py-2"
							data-testid="board-nav-row"
							onclick={() => pushRow(main.stepId, entry.row.id)}
						>
							<span class="timeline-header-line min-w-0">
								<span class="timeline-header-index">{entry.mark}</span>
								<span class="timeline-header-title">{entry.row.label}</span>
							</span>
						</Button>
					</li>
				{/each}
			</ul>
		{:else}
			<ul class="board-nav-list" data-testid="board-nav-task-list">
				{#each stepProjection.substeps ?? [] as entry (entry.sub.substepId)}
					<li>
						{#if entry.address}
							<Button
								type="button"
								variant="outline"
								class="board-nav-list-btn h-auto w-full justify-start gap-2 px-3 py-2"
								data-testid="board-nav-task"
								data-address-key={taskAddressKey(entry.address)}
								onclick={() => entry.address && pushTask(entry.address)}
							>
								<span class="timeline-header-line min-w-0">
									<span class="timeline-header-index">{entry.mark}</span>
									<span class="timeline-header-title">{entry.sub.title}</span>
								</span>
							</Button>
						{:else}
							<span class="board-nav-list-static timeline-header-line">
								<span class="timeline-header-index">{entry.mark}</span>
								<span class="timeline-header-title">{entry.sub.title}</span>
							</span>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
	{:else if main.kind === 'row' && rowProjection}
		<ul class="board-nav-list" data-testid="board-nav-task-list">
			{#each rowProjection.substeps as entry (entry.sub.substepId)}
				<li>
					{#if entry.address}
						<Button
							type="button"
							variant="outline"
							class="board-nav-list-btn h-auto w-full justify-start gap-2 px-3 py-2"
							data-testid="board-nav-task"
							data-address-key={taskAddressKey(entry.address)}
							onclick={() => entry.address && pushTask(entry.address)}
						>
							<span class="timeline-header-line min-w-0">
								<span class="timeline-header-index">{entry.mark}</span>
								<span class="timeline-header-title">{entry.sub.title}</span>
							</span>
						</Button>
					{:else}
						<span class="board-nav-list-static timeline-header-line">
							<span class="timeline-header-index">{entry.mark}</span>
							<span class="timeline-header-title">{entry.sub.title}</span>
						</span>
					{/if}
				</li>
			{/each}
		</ul>
	{:else if main.kind === 'task'}
		{@const addr = main.address}
		{@const sub = taskVisible?.sub}
		{@const seed =
			sub?.href != null
				? (parseTaskHref(sub.href, view.stream, view.instance)?.seed ?? {})
				: {}}
		{@const t = frameTitle(main, view, visibleSteps)}
		<section
			class="board-nav-task-pane"
			data-testid="board-nav-task-pane"
			data-address-key={taskAddressKey(addr)}
			tabindex="-1"
		>
			{#if t.mark || t.title}
				<header class="timeline-header-line mb-3">
					{#if t.mark}
						<span class="timeline-header-index">{t.mark}</span>
					{/if}
					<span class="timeline-header-title">{t.title}</span>
				</header>
			{/if}
			<EmbeddedTaskPanel
				address={addr}
				entry={getEntry(addr)}
				{seed}
				submitMany={!!sub?.submitMany}
				submissions={sub?.submissions ?? []}
				focused={true}
				confirmRecap={confirmRecapFor(addr)}
				orgActionable={sub ? !!sub.orgActionable : true}
				open={true}
				onOpenChange={() => {}}
				onFocus={() => onFocus(addr)}
				onCommitted={(outcome) => onCommitted(addr, outcome)}
				onAcceptStale={() => onAcceptStale(addr)}
			/>
		</section>
	{/if}
</div>

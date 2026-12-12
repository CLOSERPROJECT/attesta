<script lang="ts">
	import type { ClassValue } from 'svelte/elements';

	import { streamStatusLabel } from './timeline/stream-status-label.js';
	import type { TaskStatus } from './types.js';

	type Props = {
		status: TaskStatus;
		class?: ClassValue;
	};

	let { status, class: className }: Props = $props();

	/** Experiment step-chrome `.status` tones (todo blue, active primary, rest gray). */
	const tone = $derived(
		status === 'todo'
			? 'border-[#5385d1] text-[#5385d1] bg-[color-mix(in_srgb,#5385d1_5%,transparent)]'
			: status === 'active'
				? 'border-primary text-primary bg-[color-mix(in_srgb,var(--primary)_5%,transparent)]'
				: 'border-[#b3b3b3] text-[#b3b3b3] bg-[color-mix(in_srgb,#b3b3b3_5%,transparent)]'
	);
</script>

<span
	class={[
		'inline-flex min-w-[15ch] shrink-0 items-center justify-center rounded border px-2 py-0.5 text-center text-xs font-normal tracking-[0.04em]',
		tone,
		className
	]}
	data-status={status}
>
	{streamStatusLabel(status)}
</span>

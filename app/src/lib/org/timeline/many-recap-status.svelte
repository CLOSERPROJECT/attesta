<script lang="ts">
	import CircleAlert from '@lucide/svelte/icons/circle-alert';
	import Inbox from '@lucide/svelte/icons/inbox';
	import LoaderCircle from '@lucide/svelte/icons/loader-circle';

	type Variant = 'empty' | 'loading' | 'error';

	type Props = {
		variant: Variant;
		message: string;
		/** Soften empty/loading text; ignored for error (always alert red). */
		muted?: boolean;
	};

	let { variant, message, muted = false }: Props = $props();

	const testId = $derived(
		variant === 'empty'
			? 'many-recap-empty'
			: variant === 'loading'
				? 'many-recap-loading-row'
				: 'many-recap-error'
	);

	const toneClass = $derived(
		variant === 'error'
			? 'text-destructive'
			: variant === 'empty' || muted
				? 'text-muted-foreground'
				: 'text-foreground'
	);
</script>

<div
	class={['flex items-center justify-center gap-2', toneClass]}
	data-testid={testId}
	role={variant === 'error' ? 'alert' : undefined}
>
	{#if variant === 'empty'}
		<Inbox class="size-4 shrink-0" aria-hidden="true" />
	{:else if variant === 'loading'}
		<LoaderCircle class="size-4 shrink-0 animate-spin" aria-hidden="true" />
	{:else}
		<CircleAlert class="size-4 shrink-0" aria-hidden="true" />
	{/if}
	<p class="m-0 text-sm">{message}</p>
</div>

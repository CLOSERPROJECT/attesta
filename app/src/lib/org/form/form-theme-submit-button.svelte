<script lang="ts">
	import Check from '@lucide/svelte/icons/check';
	import { buttonAttributes, getFormContext, type ComponentProps } from '@sjsf/form';
	import { getThemeContext } from '@sjsf/shadcn4-theme';

	import { tryGetTaskFormSubmitContext } from './task-form-submit-context.js';

	const { children, config }: ComponentProps['submitButton'] = $props();

	const ctx = getFormContext();
	const themeCtx = getThemeContext();
	const { Button } = $derived(themeCtx.components);
	const omitSubmit = $derived(!!tryGetTaskFormSubmitContext()?.omitSubmit);
</script>

{#if !omitSubmit}
	<Button {...buttonAttributes(ctx, config, 'shadcn4SubmitButton', 'submit', {})}>
		<Check data-icon="inline-start" aria-hidden="true" />
		{@render children()}
	</Button>
{/if}

<script lang="ts">
	import Check from '@lucide/svelte/icons/check';
	import LoaderCircle from '@lucide/svelte/icons/loader-circle';
	import { buttonAttributes, getFormContext, type ComponentProps } from '@sjsf/form';
	import { getThemeContext } from '@sjsf/shadcn4-theme';

	import * as m from '#lib/paraglide/messages.js';

	import ActingRoleField from './acting-role-field.svelte';
	import { tryGetTaskFormSubmitContext } from './task-form-submit-context.js';

	const { children, config }: ComponentProps['submitButton'] = $props();

	const ctx = getFormContext();
	const themeCtx = getThemeContext();
	const { Button } = $derived(themeCtx.components);
	const submit = tryGetTaskFormSubmitContext();
	const submitting = $derived(!!submit?.submitting);
</script>

{#if !submit?.omitSubmit}
	{#if submit?.acting}
		<ActingRoleField choice={submit.acting} />
	{/if}
	<Button
		{...buttonAttributes(ctx, config, 'shadcn4SubmitButton', 'submit', {})}
		aria-busy={submitting}
	>
		{#if submitting}
			<LoaderCircle
				data-icon="inline-start"
				class="animate-spin motion-reduce:animate-none"
				aria-hidden="true"
			/>
			{m.committing()}
		{:else}
			<Check data-icon="inline-start" aria-hidden="true" />
			{@render children()}
		{/if}
	</Button>
{/if}

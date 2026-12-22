<script lang="ts">
	import * as m from '#lib/paraglide/messages.js';

	import type { ActingRoleChoice } from './acting-role.svelte.js';

	let { choice }: { choice: ActingRoleChoice } = $props();

	const id = $props.id();
</script>

{#if choice.choices.length > 0}
	<div
		class="grid gap-2"
		data-testid="acting-role"
		role="radiogroup"
		aria-required="true"
		aria-invalid={choice.missing}
		aria-labelledby={`${id}-label`}
		aria-describedby={choice.missing ? `${id}-missing` : undefined}
	>
		<span id={`${id}-label`} class="text-sm font-medium">{m.acting_as()}</span>
		<div class="grid grid-cols-[repeat(auto-fit,minmax(9rem,1fr))] gap-2">
			{#each choice.choices as option (option.slug)}
				<label
					class="flex min-h-11 cursor-pointer items-center gap-2 rounded-[var(--input-radius,2px)] bg-[var(--input)] p-3 has-checked:bg-[color-mix(in_srgb,var(--primary)_12%,var(--input))] has-checked:outline-2 has-checked:outline-primary has-disabled:cursor-not-allowed has-disabled:opacity-50"
				>
					<input
						type="radio"
						name={`${id}-role`}
						value={option.slug}
						checked={choice.role === option.slug}
						onchange={() => choice.pick(option.slug)}
						data-acting-role
					/>
					<span class="leading-tight wrap-anywhere">{option.name}</span>
				</label>
			{/each}
		</div>
		{#if choice.missing}
			{#key choice.refusals}
				<p id={`${id}-missing`} class="m-0 text-sm text-destructive" role="alert">
					{m.acting_as_missing()}
				</p>
			{/key}
		{/if}
	</div>
{/if}

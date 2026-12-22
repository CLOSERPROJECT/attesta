<script lang="ts">
	import type { ComponentProps } from '@sjsf/form';
	import MultiEnumField from '@sjsf/form/fields/extra/multi-enum.svelte';

	let { value = $bindable(), config, ...props }: ComponentProps['multiEnumField'] = $props();
</script>

<!-- An optional choice can be taken back: an empty list may be refused where none is not.
     For a required one it is the other way round: none is refused, an empty list may be allowed. -->
<MultiEnumField
	{...props}
	{config}
	bind:value={() => value, (next) => (value = next?.length || config.required ? next : undefined)}
/>

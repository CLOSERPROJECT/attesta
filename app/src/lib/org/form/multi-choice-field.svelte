<script lang="ts">
	import type { ComponentProps } from '@sjsf/form';
	import MultiEnumField from '@sjsf/form/fields/extra/multi-enum.svelte';

	let { value = $bindable(), ...props }: ComponentProps['multiEnumField'] = $props();
</script>

<!-- An optional choice can be taken back: an empty list may be refused where none is not. -->
<MultiEnumField
	{...props}
	bind:value={() => value, (next) => (value = next?.length ? next : undefined)}
/>

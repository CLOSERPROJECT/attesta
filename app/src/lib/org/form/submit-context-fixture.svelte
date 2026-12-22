<script lang="ts">
	import { createConfigForm } from './create-config-form.svelte.js';
	import ConfigForm from './config-form.svelte';
	import { setTaskFormSubmitContext } from './task-form-submit-context.js';

	let { omitSubmit }: { omitSubmit: boolean } = $props();

	setTaskFormSubmitContext({
		get omitSubmit() {
			return omitSubmit;
		}
	});

	const form = createConfigForm(
		{ schema: { type: 'object', properties: { note: { type: 'string' } } }, uiSchema: {} },
		() => ({}),
		() => {},
		{ seedValue: () => {} }
	);
</script>

<ConfigForm {form} />

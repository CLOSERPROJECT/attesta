<script lang="ts">
	import type { Schema, UiSchemaRoot } from '@sjsf/form';

	import ConfigForm from './config-form.svelte';
	import { createConfigForm } from './create-config-form.svelte.js';
	import { FormUploads } from './form-uploads.svelte.js';
	import { setFormUploadsContext } from './form-uploads-context.js';

	let {
		schema,
		uiSchema,
		value
	}: { schema: Schema; uiSchema: UiSchemaRoot; value: Record<string, unknown> } = $props();

	const uploads = new FormUploads();
	uploads.join({
		port: () => ({ upload: () => Promise.reject() }),
		target: () => ({ stream: '', instance: '', jobId: '', taskId: '', jobInstanceId: '' }),
		onStart: () => {}
	});
	setFormUploadsContext(uploads);

	// svelte-ignore state_referenced_locally
	const form = createConfigForm(
		{ schema, uiSchema },
		() => value,
		() => {},
		{ seedValue: () => {} }
	);
</script>

<ConfigForm {form} />

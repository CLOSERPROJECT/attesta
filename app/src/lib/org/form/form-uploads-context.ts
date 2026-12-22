import { getContext, hasContext, setContext } from 'svelte';

import type { FormUploads } from './form-uploads.svelte.js';

const KEY = Symbol('attesta-form-uploads');

export function setFormUploadsContext(uploads: FormUploads): void {
	setContext(KEY, uploads);
}

export function tryGetFormUploadsContext(): FormUploads | null {
	return hasContext(KEY) ? getContext(KEY) : null;
}

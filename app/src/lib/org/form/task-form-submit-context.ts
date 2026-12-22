import { getContext, hasContext, setContext } from 'svelte';

const KEY = Symbol('attesta-task-form-submit');

export type TaskFormSubmitContext = {
	omitSubmit: boolean;
	/** This form is on its way to the server. */
	submitting: boolean;
};

export function setTaskFormSubmitContext(ctx: TaskFormSubmitContext): void {
	setContext(KEY, ctx);
}

export function tryGetTaskFormSubmitContext(): TaskFormSubmitContext | null {
	return hasContext(KEY) ? getContext(KEY) : null;
}

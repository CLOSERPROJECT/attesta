import { getContext, hasContext, setContext } from 'svelte';

/** Live `$catalogs` / bundle `bindings.catalogs` for form widgets (e.g. radio tiles). */
export type FormCatalogsContext = {
	getCatalogs: () => unknown;
};

const KEY = Symbol('attesta-form-catalogs');

export function setFormCatalogsContext(ctx: FormCatalogsContext): void {
	setContext(KEY, ctx);
}

export function tryGetFormCatalogsContext(): FormCatalogsContext | null {
	return hasContext(KEY) ? getContext(KEY) : null;
}

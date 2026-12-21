import type { Schema, UiSchemaRoot } from '@sjsf/form';
import type { DerivedKeyEntry } from './derived-keys.js';

export type ChromeReadonly = {
	id: string;
	kind: 'readonly';
	expr: string;
	after?: string;
	before?: string;
};

/** Server-painted chrome (`dataReport`, `measures`); SPA paints `bindings.chromeDisplay[id]` only. */
export type ChromeServerDisplay = {
	id: string;
	kind: 'dataReport' | 'measures';
	title?: string;
	before?: string;
	after?: string;
	/** Authored on server; optional on wire if Go strips it after eval. */
	expr?: string;
};

export type ChromeEntry = ChromeReadonly | ChromeServerDisplay;

/** Frozen FormPlan — produced from a server TaskFormBundle, never client compile. */
export type TaskFormPlan = {
	surface: 'live';
	schemas: { schema: Schema; uiSchema: UiSchemaRoot };
	derived?: Record<string, DerivedKeyEntry>;
	chrome: readonly ChromeEntry[];
	chromeFieldIds: readonly string[];
	projectionKey: string;
	sealSubmission: (value: Record<string, unknown>) => Record<string, unknown>;
};

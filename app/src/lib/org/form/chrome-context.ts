import { getContext, hasContext, setContext } from 'svelte';
import type { ChromeTone } from './chrome-tone.js';
import type { PassportStatement } from './passport-statement.js';

export type ChromeRecapRowDisplay = {
	label: string;
	value: string | null;
	error: string | null;
	tone: ChromeTone | null;
};

/** One section for server-painted chrome (`kind: dataReport`; server chromeDisplay fills). */
export type ChromeDataReportSectionDisplay = {
	id: string;
	/** Secondary ids — muted chrome text only, never their own section. */
	secondaryIds?: readonly string[];
	rows?: readonly ChromeRecapRowDisplay[];
};

export type ChromeDisplay = {
	value: string | null;
	error: string | null;
	/** Present for server-painted chrome (`dataReport`, `measures`). */
	title?: string | null;
	/**
	 * Flat row list for flat `kind: dataReport` / `measures`.
	 * When non-empty and `sections` empty/absent, dataReportField paints title+rows.
	 */
	rows?: readonly ChromeRecapRowDisplay[];
	/**
	 * Multi-load sections for `kind: dataReport` (e.g. loadedExtracted).
	 * Sections mode when non-empty; flat `rows` paint when sections empty/absent.
	 */
	sections?: readonly ChromeDataReportSectionDisplay[];
	/** What an e-mail address kept off a Passport; an empty name cannot be shown. */
	emailLeftOut?: readonly string[];
	/** The rows shown with an error will not be in the Passport. */
	errorsLeftOut?: boolean;
	/** The files that anyone can open once the Passport is issued. */
	publicFiles?: readonly string[];
	/** The files that the Passport only says to exist. */
	keptFiles?: readonly string[];
	/** Present on the preview of a Passport. */
	passport?: PassportStatement;
};

export type ChromeContext = {
	get: (id: string) => ChromeDisplay;
};

const KEY = Symbol('attesta-chrome-context');

export function setChromeContext(ctx: ChromeContext): void {
	setContext(KEY, ctx);
}

export function getChromeContext(): ChromeContext {
	if (!hasContext(KEY)) {
		throw new Error('chrome context is missing — mount ConfigForm with LiveTaskForm first');
	}
	return getContext(KEY);
}

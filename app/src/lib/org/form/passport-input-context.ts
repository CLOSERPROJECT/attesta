import { getContext, hasContext, setContext } from 'svelte';

import type { InputCandidatesPort } from '../input-candidates-port.js';

const KEY = Symbol('attesta-passport-input');

/** What the picker needs beyond its own uiSchema: the open Task's stream and the API port. */
export type PassportInputContext = {
	stream: string;
	port: InputCandidatesPort;
};

export function setPassportInputContext(ctx: PassportInputContext): void {
	setContext(KEY, ctx);
}

export function tryGetPassportInputContext(): PassportInputContext | null {
	return hasContext(KEY) ? getContext(KEY) : null;
}

import type { TaskStatus } from '../types.js';

export type NestKind = 'step' | 'row' | 'substep';
export type FadeLevel = 'none' | 'soft' | 'strong';
type Flag = 'true' | 'false';

export type PageChromeAttrs = {
	'data-act-now-open': Flag;
};

export type NestChromeInput = {
	nest: NestKind;
	status: TaskStatus | undefined;
	/** Substep body open; step/row pass their collapsible state, which never exempts a header. */
	open: boolean;
	pageActNowOpen: boolean;
	/** Step/row holds the open act-now substep; ignored for substeps. */
	containsOpenActNow: boolean;
	/** Stream status `done` presentation: nothing fades. */
	archive: boolean;
};

export type NestChromeAttrs = {
	'data-nest': NestKind;
	'data-status': TaskStatus | undefined;
	'data-state': 'open' | 'closed';
	'data-act-now': Flag;
	'data-header-dim': Flag;
	'data-fade': FadeLevel;
};

function assertNever(value: never): never {
	throw new Error(`Unhandled task status: ${String(value)}`);
}

/** Only `todo` is the viewer's turn; `active` belongs to another role. */
export function isActNow(status: TaskStatus | undefined): boolean {
	return status === 'todo';
}

/** Fade of a closed substep card by status. */
function closedFade(status: TaskStatus): FadeLevel {
	switch (status) {
		case 'upcoming':
			return 'strong';
		case 'done':
		case 'idle':
			return 'soft';
		case 'todo':
		case 'active':
			return 'none';
		default:
			return assertNever(status);
	}
}

function flag(on: boolean): Flag {
	return on ? 'true' : 'false';
}

export function pageChromeAttrs(opts: { actNowOpen: boolean }): PageChromeAttrs {
	return { 'data-act-now-open': flag(opts.actNowOpen) };
}

export function nestChromeAttrs(input: NestChromeInput): NestChromeAttrs {
	const { nest, status, open, pageActNowOpen, containsOpenActNow, archive } = input;
	const isSubstep = nest === 'substep';
	const headerExempt = isSubstep ? open : containsOpenActNow;
	// The page gate already dims every closed header; stacking the card fade on top made closed tasks illegible.
	const fadeable = isSubstep && !open && !archive && !pageActNowOpen && status !== undefined;
	return {
		'data-nest': nest,
		'data-status': status,
		'data-state': open ? 'open' : 'closed',
		'data-act-now': flag(isSubstep && isActNow(status)),
		'data-header-dim': flag(pageActNowOpen && !headerExempt),
		'data-fade': fadeable ? closedFade(status) : 'none'
	};
}

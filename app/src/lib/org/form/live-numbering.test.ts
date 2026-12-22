import { describe, expect, test } from 'vitest';

import {
	forChrome,
	holdLiveNumbering,
	settleLiveNumberingPeek,
	transitionLiveNumbering,
	unboundLiveNumbering
} from './live-numbering.js';

describe('forChrome', () => {
	test('seed, peeked, and pending bind their maps', () => {
		expect(forChrome({ kind: 'seed', map: { lot: 3 } })).toEqual({ lot: 3 });
		expect(forChrome({ kind: 'peeked', map: { lot: 4 } })).toEqual({ lot: 4 });
		expect(forChrome({ kind: 'pending', map: { lot: 3 } })).toEqual({ lot: 3 });
	});

	test('unbound leaves $next unbound', () => {
		expect(forChrome({ kind: 'unbound' })).toBeUndefined();
		expect(forChrome(unboundLiveNumbering())).toBeUndefined();
	});
});

describe('transitionLiveNumbering', () => {
	const baseline = { lot: 7 };

	test('omitted baseline → unbound, no peek', () => {
		expect(transitionLiveNumbering(undefined, { client: 'CO' }, {})).toEqual({
			state: { kind: 'unbound' },
			shouldPeek: false
		});
	});

	test('empty baseline (key present) → seed empty / peek when dirty', () => {
		expect(transitionLiveNumbering({}, { client: 'CO' }, { client: 'CO' })).toEqual({
			state: { kind: 'seed', map: {} },
			shouldPeek: false
		});
		expect(transitionLiveNumbering({}, { client: 'XX' }, { client: 'CO' })).toEqual({
			state: { kind: 'pending', map: {} },
			shouldPeek: true
		});
	});

	test('draft equals initial → seed baseline, no peek', () => {
		const draft = { client: 'CO' };
		expect(transitionLiveNumbering(baseline, draft, { ...draft })).toEqual({
			state: { kind: 'seed', map: baseline },
			shouldPeek: false
		});
	});

	test('dirty draft → pending with hold map and shouldPeek (never clear chrome mid-flight)', () => {
		expect(
			transitionLiveNumbering(baseline, { client: 'XX' }, { client: 'CO' }, {
				kind: 'seed',
				map: baseline
			})
		).toEqual({
			state: { kind: 'pending', map: baseline },
			shouldPeek: true
		});
		expect(
			transitionLiveNumbering(baseline, { client: 'YY' }, { client: 'CO' }, {
				kind: 'peeked',
				map: { lot: 9 }
			})
		).toEqual({
			state: { kind: 'pending', map: { lot: 9 } },
			shouldPeek: true
		});
		expect(
			transitionLiveNumbering(baseline, { client: 'ZZ' }, { client: 'CO' }, {
				kind: 'pending',
				map: { lot: 9 }
			})
		).toEqual({
			state: { kind: 'pending', map: { lot: 9 } },
			shouldPeek: true
		});
	});

	test('dirty with no previous still holds baseline for chrome (not unbound)', () => {
		const { state, shouldPeek } = transitionLiveNumbering(
			baseline,
			{ client: 'XX' },
			{ client: 'CO' }
		);
		expect(shouldPeek).toBe(true);
		expect(state).toEqual({ kind: 'pending', map: baseline });
		expect(forChrome(state)).toEqual(baseline);
	});
});

describe('settleLiveNumberingPeek', () => {
	test('map → peeked; omit → unbound (no baseline fallback)', () => {
		expect(settleLiveNumberingPeek({ lot: 9 })).toEqual({ kind: 'peeked', map: { lot: 9 } });
		expect(settleLiveNumberingPeek(undefined)).toEqual({ kind: 'unbound' });
		expect(forChrome(settleLiveNumberingPeek(undefined))).toBeUndefined();
	});

	test('empty map still peeks (omit vs empty is wire shape)', () => {
		expect(settleLiveNumberingPeek({})).toEqual({ kind: 'peeked', map: {} });
		expect(forChrome(settleLiveNumberingPeek({}))).toEqual({});
	});
});

describe('holdLiveNumbering (form that takes no Commit)', () => {
	const baseline = { lot: 7 };

	test('keeps the last number shown, settled or mid-flight', () => {
		for (const kind of ['seed', 'peeked', 'pending'] as const) {
			expect(forChrome(holdLiveNumbering(baseline, { kind, map: { lot: 9 } }))).toEqual({
				lot: 9
			});
		}
	});

	test('a peek refused before the form learned it was blocked leaves no error', () => {
		expect(forChrome(holdLiveNumbering(baseline, settleLiveNumberingPeek(undefined)))).toEqual(
			baseline
		);
	});

	test('omitted baseline stays unbound', () => {
		expect(holdLiveNumbering(undefined, unboundLiveNumbering())).toEqual({ kind: 'unbound' });
	});
});

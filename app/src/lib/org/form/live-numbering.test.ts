import { describe, expect, test } from 'vitest';

import {
	forChrome,
	settleLiveNumberingPeek,
	transitionLiveNumbering,
	unboundLiveNumbering
} from './live-numbering.js';

describe('forChrome', () => {
	test('seed and peeked bind their maps', () => {
		expect(forChrome({ kind: 'seed', map: { lot: 3 } })).toEqual({ lot: 3 });
		expect(forChrome({ kind: 'peeked', map: { lot: 4 } })).toEqual({ lot: 4 });
	});

	test('pending and unbound leave $next unbound', () => {
		expect(forChrome({ kind: 'pending' })).toBeUndefined();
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
			state: { kind: 'pending' },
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

	test('dirty draft → pending and shouldPeek (never seed)', () => {
		expect(transitionLiveNumbering(baseline, { client: 'XX' }, { client: 'CO' })).toEqual({
			state: { kind: 'pending' },
			shouldPeek: true
		});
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

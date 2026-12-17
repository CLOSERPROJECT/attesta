import { describe, expect, test } from 'vitest';

import { draftMarkVisible } from './timeline-draft-mark.js';

describe('draftMarkVisible', () => {
	test('done never shows Bozza even when draft is dirty', () => {
		expect(draftMarkVisible({ status: 'done', hasDirtyDraft: true })).toBe(false);
		expect(draftMarkVisible({ status: 'done', hasDirtyDraft: false })).toBe(false);
	});

	test('non-done shows Bozza only when draft is dirty', () => {
		expect(draftMarkVisible({ status: 'active', hasDirtyDraft: true })).toBe(true);
		expect(draftMarkVisible({ status: 'idle', hasDirtyDraft: true })).toBe(true);
		expect(draftMarkVisible({ status: 'upcoming', hasDirtyDraft: true })).toBe(true);
		expect(draftMarkVisible({ status: 'active', hasDirtyDraft: false })).toBe(false);
		expect(draftMarkVisible({ status: undefined, hasDirtyDraft: true })).toBe(true);
		expect(draftMarkVisible({ status: null, hasDirtyDraft: false })).toBe(false);
	});
});

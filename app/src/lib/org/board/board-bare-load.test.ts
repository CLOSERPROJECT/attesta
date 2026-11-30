import { describe, expect, test } from 'vitest';

import { shouldApplyBareLoadPolicy } from './board-bare-load.js';

describe('shouldApplyBareLoadPolicy', () => {
	const base = {
		focusFromUrl: false,
		hasSelection: false,
		suppressAutoFocus: false,
		scopeKey: 'pv|261102-1',
		appliedScopeKey: null as string | null
	};

	test('applies once on bare scope entry', () => {
		expect(shouldApplyBareLoadPolicy(base)).toBe(true);
	});

	test('does not re-apply after clearSelection on same scope', () => {
		expect(
			shouldApplyBareLoadPolicy({ ...base, appliedScopeKey: base.scopeKey })
		).toBe(false);
	});

	test('re-applies when scope changes', () => {
		expect(
			shouldApplyBareLoadPolicy({
				...base,
				scopeKey: 'pv|other',
				appliedScopeKey: 'pv|261102-1'
			})
		).toBe(true);
	});

	test('skips when URL focus, selection, or suppress', () => {
		expect(shouldApplyBareLoadPolicy({ ...base, focusFromUrl: true })).toBe(false);
		expect(shouldApplyBareLoadPolicy({ ...base, hasSelection: true })).toBe(false);
		expect(shouldApplyBareLoadPolicy({ ...base, suppressAutoFocus: true })).toBe(false);
	});
});

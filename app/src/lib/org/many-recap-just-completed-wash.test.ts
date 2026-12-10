import { afterEach, describe, expect, test } from 'vitest';

import {
	claimJustCompletedWash,
	resetJustCompletedWash
} from './many-recap-just-completed-wash.js';

describe('claimJustCompletedWash', () => {
	afterEach(() => {
		resetJustCompletedWash();
	});

	test('first claim for an id starts the wash', () => {
		expect(claimJustCompletedWash('sub-1')).toBe(true);
	});

	test('same id cannot start again (Done collapsible remount)', () => {
		expect(claimJustCompletedWash('sub-1')).toBe(true);
		expect(claimJustCompletedWash('sub-1')).toBe(false);
	});

	test('undefined never starts', () => {
		expect(claimJustCompletedWash(undefined)).toBe(false);
		expect(claimJustCompletedWash('sub-1')).toBe(true);
	});

	test('new submit id gets a fresh wash', () => {
		expect(claimJustCompletedWash('sub-1')).toBe(true);
		expect(claimJustCompletedWash('sub-1')).toBe(false);
		expect(claimJustCompletedWash('sub-2')).toBe(true);
		expect(claimJustCompletedWash('sub-2')).toBe(false);
	});
});

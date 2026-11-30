import { describe, expect, test } from 'vitest';

import { navRoleBadgesFromLoad, splitNavRoleBadges } from './nav-role-badges.js';

describe('navRoleBadgesFromLoad', () => {
	test('prefers roleBadges when present', () => {
		expect(
			navRoleBadgesFromLoad({
				roles: ['administration'],
				roleBadges: [{ id: 'administration', label: 'Administration', palette: 'blue' }]
			})
		).toEqual([{ id: 'administration', label: 'Administration', palette: 'blue' }]);
	});

	test('falls back to slug chips', () => {
		expect(navRoleBadgesFromLoad({ roles: ['logistic', 'line'] })).toEqual([
			{ id: 'logistic', label: 'logistic', palette: 'fallback' },
			{ id: 'line', label: 'line', palette: 'fallback' }
		]);
	});
});

describe('splitNavRoleBadges', () => {
	test('single role has no overflow', () => {
		expect(
			splitNavRoleBadges([{ id: 'a', label: 'A', palette: 'blue' }])
		).toEqual({
			primary: { id: 'a', label: 'A', palette: 'blue' },
			overflow: []
		});
	});

	test('multi role yields primary + overflow', () => {
		const badges = [
			{ id: 'a', label: 'A', palette: 'blue' },
			{ id: 'b', label: 'B', palette: 'cyan' },
			{ id: 'c', label: 'C', palette: 'orange' }
		];
		expect(splitNavRoleBadges(badges)).toEqual({
			primary: badges[0],
			overflow: [badges[1], badges[2]]
		});
	});

	test('empty', () => {
		expect(splitNavRoleBadges([])).toEqual({ primary: null, overflow: [] });
	});
});

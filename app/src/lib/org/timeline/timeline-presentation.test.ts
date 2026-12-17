import { describe, expect, test } from 'vitest';

import {
	defaultShowAllForStatus,
	nestOpenForToggle,
	nestStatusChipShown,
	statusChrome,
	timelinePresentation,
	toggleEffects,
	visibleRoleBadges
} from './timeline-presentation.js';

describe('statusChrome', () => {
	test('done archive pack', () => {
		expect(statusChrome('done')).toEqual({
			showAllFilterVisible: true,
			nestStatusChips: false,
			instanceStatusChip: true,
			passportsAsideAutoVisible: true,
			dppRevealButtonVisible: false,
			archive: true
		});
	});

	test('active / missing status pack', () => {
		expect(statusChrome('active')).toEqual({
			showAllFilterVisible: true,
			nestStatusChips: true,
			instanceStatusChip: false,
			passportsAsideAutoVisible: false,
			dppRevealButtonVisible: true,
			archive: false
		});
		expect(statusChrome(undefined).nestStatusChips).toBe(true);
		expect(statusChrome(null).archive).toBe(false);
	});
});

describe('toggleEffects', () => {
	test('mirrors Show-all onto projectAll', () => {
		expect(toggleEffects(true)).toEqual({ projectAll: true });
		expect(toggleEffects(false)).toEqual({ projectAll: false });
	});
});

describe('defaultShowAllForStatus', () => {
	test('done defaults on; active / missing stay off', () => {
		expect(defaultShowAllForStatus('done')).toBe(true);
		expect(defaultShowAllForStatus('active')).toBe(false);
		expect(defaultShowAllForStatus(undefined)).toBe(false);
		expect(defaultShowAllForStatus(null)).toBe(false);
	});
});

describe('trail outcomes', () => {
	const badges = [{ id: 'a', label: 'A', palette: 'blue' }];

	test('visibleRoleBadges follows projectAll', () => {
		expect(visibleRoleBadges(timelinePresentation('done', true), badges)).toEqual(badges);
		expect(visibleRoleBadges(timelinePresentation('done', false), badges)).toEqual([]);
	});

	test('nestStatusChipShown follows nestStatusChips', () => {
		expect(nestStatusChipShown(timelinePresentation('active', false), 'todo')).toBe(true);
		expect(nestStatusChipShown(timelinePresentation('done', true), 'todo')).toBe(false);
	});

	test('nestOpenForToggle forces open on Show-all and stays sticky off', () => {
		expect(nestOpenForToggle(false, timelinePresentation('active', true))).toBe(true);
		expect(nestOpenForToggle(true, timelinePresentation('active', true))).toBe(true);
		expect(nestOpenForToggle(true, timelinePresentation('active', false))).toBe(true);
		expect(nestOpenForToggle(false, timelinePresentation('active', false))).toBe(false);
	});
});

describe('timelinePresentation', () => {
	test('active + actionable-only', () => {
		expect(timelinePresentation('active', false)).toEqual({
			...statusChrome('active'),
			...toggleEffects(false)
		});
	});

	test('active + show-all toggle', () => {
		expect(timelinePresentation('active', true)).toEqual({
			...statusChrome('active'),
			...toggleEffects(true)
		});
	});

	test('done + show-all (default)', () => {
		expect(timelinePresentation('done', true)).toEqual({
			...statusChrome('done'),
			...toggleEffects(true)
		});
	});

	test('done + show-all off keeps archive chrome', () => {
		expect(timelinePresentation('done', false)).toEqual({
			...statusChrome('done'),
			...toggleEffects(false)
		});
	});

	test('missing status behaves as active', () => {
		expect(timelinePresentation(undefined, false).projectAll).toBe(false);
		expect(timelinePresentation(null, true).projectAll).toBe(true);
		expect(timelinePresentation('', false).instanceStatusChip).toBe(false);
		expect(timelinePresentation(undefined, false).passportsAsideAutoVisible).toBe(false);
		expect(timelinePresentation(undefined, false).dppRevealButtonVisible).toBe(true);
	});
});

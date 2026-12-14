import { describe, expect, test } from 'vitest';

import { timelinePresentation } from './timeline-presentation.js';

describe('timelinePresentation', () => {
	test('active + actionable-only', () => {
		expect(timelinePresentation('active', false)).toEqual({
			projectAll: false,
			showAllFilterVisible: true,
			nestStatusChips: true,
			roleBadges: false,
			instanceStatusChip: false,
			passportsAsideAutoVisible: false,
			dppRevealButtonVisible: true,
			archive: false
		});
	});

	test('active + show-all toggle', () => {
		expect(timelinePresentation('active', true)).toEqual({
			projectAll: true,
			showAllFilterVisible: true,
			nestStatusChips: true,
			roleBadges: true,
			instanceStatusChip: false,
			passportsAsideAutoVisible: false,
			dppRevealButtonVisible: true,
			archive: false
		});
	});

	test('done archive ignores toggle', () => {
		const expected = {
			projectAll: true,
			showAllFilterVisible: false,
			nestStatusChips: false,
			roleBadges: false,
			instanceStatusChip: true,
			passportsAsideAutoVisible: true,
			dppRevealButtonVisible: false,
			archive: true
		};
		expect(timelinePresentation('done', false)).toEqual(expected);
		expect(timelinePresentation('done', true)).toEqual(expected);
	});

	test('missing status behaves as active', () => {
		expect(timelinePresentation(undefined, false).projectAll).toBe(false);
		expect(timelinePresentation(null, true).projectAll).toBe(true);
		expect(timelinePresentation('', false).instanceStatusChip).toBe(false);
		expect(timelinePresentation(undefined, false).passportsAsideAutoVisible).toBe(false);
		expect(timelinePresentation(undefined, false).dppRevealButtonVisible).toBe(true);
	});
});

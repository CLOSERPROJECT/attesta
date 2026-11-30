import { describe, expect, test } from 'vitest';

import { timelineSubstepShowsTaskPanel } from './timeline-substep-embed.js';

describe('timelineSubstepShowsTaskPanel', () => {
	test('no address → never panel', () => {
		expect(
			timelineSubstepShowsTaskPanel({
				hasAddress: false,
				orgActionable: true,
				confirmRecap: true,
				justCompleted: true,
				submissionCount: 3
			})
		).toBe(false);
	});

	test('orgActionable → panel', () => {
		expect(
			timelineSubstepShowsTaskPanel({
				hasAddress: true,
				orgActionable: true,
				confirmRecap: false,
				justCompleted: false,
				submissionCount: 0
			})
		).toBe(true);
	});

	test('locked after stay: confirmRecap / justCompleted / submissions keep panel', () => {
		const locked = {
			hasAddress: true,
			orgActionable: false,
			confirmRecap: false,
			justCompleted: false,
			submissionCount: 0
		};
		expect(timelineSubstepShowsTaskPanel(locked)).toBe(false);
		expect(timelineSubstepShowsTaskPanel({ ...locked, confirmRecap: true })).toBe(true);
		expect(timelineSubstepShowsTaskPanel({ ...locked, justCompleted: true })).toBe(true);
		expect(timelineSubstepShowsTaskPanel({ ...locked, submissionCount: 1 })).toBe(true);
	});
});

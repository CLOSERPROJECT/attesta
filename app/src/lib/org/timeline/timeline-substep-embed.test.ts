import { describe, expect, test } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import {
	timelineSubstepPreviewLocked,
	timelineSubstepShowsTaskPanel
} from './timeline-substep-embed.js';

describe('timelineSubstepShowsTaskPanel', () => {
	test('no address → never panel', () => {
		expect(
			timelineSubstepShowsTaskPanel({
				hasAddress: false,
				orgActionable: true,
				confirmRecap: true,
				justCompleted: true,
				submissionCount: 3,
				streamStatus: 'locked'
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

	test('locked Next + href (no history) → panel + previewLocked', () => {
		const locked = {
			hasAddress: true,
			orgActionable: false,
			confirmRecap: false,
			justCompleted: false,
			submissionCount: 0,
			streamStatus: 'locked'
		};
		expect(timelineSubstepShowsTaskPanel(locked)).toBe(true);
		expect(timelineSubstepPreviewLocked(locked)).toBe(true);
	});

	test('idle/done without history → no panel', () => {
		for (const streamStatus of ['idle', 'done', 'pending', 'skipped']) {
			expect(
				timelineSubstepShowsTaskPanel({
					hasAddress: true,
					orgActionable: false,
					confirmRecap: false,
					justCompleted: false,
					submissionCount: 0,
					streamStatus
				})
			).toBe(false);
		}
	});

	test('locked after stay: confirmRecap / justCompleted / submissions keep panel', () => {
		const locked = {
			hasAddress: true,
			orgActionable: false,
			confirmRecap: false,
			justCompleted: false,
			submissionCount: 0,
			streamStatus: 'locked'
		};
		expect(timelineSubstepShowsTaskPanel(locked)).toBe(true);
		expect(timelineSubstepShowsTaskPanel({ ...locked, confirmRecap: true })).toBe(true);
		expect(timelineSubstepShowsTaskPanel({ ...locked, justCompleted: true })).toBe(true);
		expect(timelineSubstepShowsTaskPanel({ ...locked, submissionCount: 1 })).toBe(true);
	});
});

describe('timelineSubstepPreviewLocked', () => {
	const base = {
		hasAddress: true,
		orgActionable: false,
		confirmRecap: false,
		justCompleted: false,
		submissionCount: 0,
		streamStatus: 'locked'
	};

	test('locked Next + address → preview', () => {
		expect(timelineSubstepPreviewLocked(base)).toBe(true);
	});

	test('not when actionable, history, or non-locked', () => {
		expect(timelineSubstepPreviewLocked({ ...base, orgActionable: true })).toBe(false);
		expect(timelineSubstepPreviewLocked({ ...base, confirmRecap: true })).toBe(false);
		expect(timelineSubstepPreviewLocked({ ...base, justCompleted: true })).toBe(false);
		expect(timelineSubstepPreviewLocked({ ...base, submissionCount: 1 })).toBe(false);
		expect(timelineSubstepPreviewLocked({ ...base, streamStatus: 'idle' })).toBe(false);
		expect(timelineSubstepPreviewLocked({ ...base, hasAddress: false })).toBe(false);
	});
});

describe('board-nav-main locked preview wiring', () => {
	test('passes previewLocked into EmbeddedTaskPanel', () => {
		const src = readFileSync(
			join(import.meta.dirname, '../board/board-nav-main.svelte'),
			'utf8'
		);
		expect(src).toContain('timelineSubstepPreviewLocked');
		expect(src).toContain('previewLocked');
	});
});

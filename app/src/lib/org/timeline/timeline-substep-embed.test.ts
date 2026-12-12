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
				streamStatus: 'upcoming'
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

	test('upcoming + href (no history) → panel + previewLocked', () => {
		const upcoming = {
			hasAddress: true,
			orgActionable: false,
			confirmRecap: false,
			justCompleted: false,
			submissionCount: 0,
			streamStatus: 'upcoming'
		};
		expect(timelineSubstepShowsTaskPanel(upcoming)).toBe(true);
		expect(timelineSubstepPreviewLocked(upcoming)).toBe(true);
	});

	test('idle/done without history → no panel', () => {
		for (const streamStatus of ['idle', 'done', 'active']) {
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

	test('upcoming after stay: confirmRecap / justCompleted / submissions keep panel', () => {
		const upcoming = {
			hasAddress: true,
			orgActionable: false,
			confirmRecap: false,
			justCompleted: false,
			submissionCount: 0,
			streamStatus: 'upcoming'
		};
		expect(timelineSubstepShowsTaskPanel(upcoming)).toBe(true);
		expect(timelineSubstepShowsTaskPanel({ ...upcoming, confirmRecap: true })).toBe(true);
		expect(timelineSubstepShowsTaskPanel({ ...upcoming, justCompleted: true })).toBe(true);
		expect(timelineSubstepShowsTaskPanel({ ...upcoming, submissionCount: 1 })).toBe(true);
	});
});

describe('timelineSubstepPreviewLocked', () => {
	const base = {
		hasAddress: true,
		orgActionable: false,
		confirmRecap: false,
		justCompleted: false,
		submissionCount: 0,
		streamStatus: 'upcoming'
	};

	test('upcoming + address → preview', () => {
		expect(timelineSubstepPreviewLocked(base)).toBe(true);
	});

	test('not when actionable, history, or non-upcoming', () => {
		expect(timelineSubstepPreviewLocked({ ...base, orgActionable: true })).toBe(false);
		expect(timelineSubstepPreviewLocked({ ...base, confirmRecap: true })).toBe(false);
		expect(timelineSubstepPreviewLocked({ ...base, justCompleted: true })).toBe(false);
		expect(timelineSubstepPreviewLocked({ ...base, submissionCount: 1 })).toBe(false);
		expect(timelineSubstepPreviewLocked({ ...base, streamStatus: 'idle' })).toBe(false);
		expect(timelineSubstepPreviewLocked({ ...base, hasAddress: false })).toBe(false);
	});
});

describe('timeline-substep shell wiring', () => {
	test('one address host; body gate is showTaskPanel, not orgActionable-only mount', () => {
		const src = readFileSync(join(import.meta.dirname, 'timeline-substep.svelte'), 'utf8');
		expect(src).toContain('timelineSubstepShowsTaskPanel');
		expect(src).toContain('timelineSubstepPreviewLocked');
		expect(src).toContain('previewLocked');
		expect(src).not.toContain('timelineSubstepUsesEmbed');
		expect(src).toMatch(/\{#if address\}/);
		expect(src).toMatch(/\{#if showTaskPanel\}/);
		expect(src).not.toMatch(/const embed = \$derived\(!!\(substep\.orgActionable && address\)\)/);
		// Recap chrome lives in EmbeddedTaskPanel, not a second accordion body.
		expect(src).not.toMatch(/import ManyRecapDoneBand/);
		expect(src).not.toMatch(/import BoardOnceRecap/);
		expect(src).toContain('m.substep_nothing_to_preview()');
		expect(src).not.toContain('No data form configured for this substep');
	});

	test('EmbeddedTaskPanel previewLocked mounts disabled form, not once-recap-only', () => {
		const src = readFileSync(
			join(import.meta.dirname, '../board/embedded-task-panel.svelte'),
			'utf8'
		);
		expect(src).toContain('previewLocked');
		expect(src).toContain('substep-form-preview');
		expect(src).toContain('formDisabled');
		expect(src).toMatch(/!orgActionable && !previewLocked/);
	});
});

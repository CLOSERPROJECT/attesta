import { describe, expect, test } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import {
	blockedPanelMounted,
	embedForcePreviewLocked,
	embedShowsTaskPanel,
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

describe('held form of a Task that takes no Commit any more', () => {
	const gate = {
		forceLeafLocked: false,
		hasAddress: true,
		orgActionable: false,
		confirmRecap: false,
		justCompleted: false,
		submissionCount: 0
	};

	test.each(['done', 'active', 'idle', 'upcoming'])('keeps its panel while %s', (streamStatus) => {
		expect(embedShowsTaskPanel({ ...gate, streamStatus, formHeld: true })).toBe(true);
		expect(embedForcePreviewLocked({ ...gate, streamStatus, formHeld: true })).toBe(false);
	});
});

describe('blockedPanelMounted', () => {
	const blocked = { previewLocked: true, blockedReason: 'Carico respinto' };

	test.each([undefined, 'idle', 'loading', 'error'])(
		'reason alone while form is %s',
		(formStatus) => {
			expect(blockedPanelMounted({ ...blocked, formStatus })).toBe(false);
		}
	);

	test('the loaded form joins the reason', () => {
		expect(blockedPanelMounted({ ...blocked, formStatus: 'ready' })).toBe(true);
	});

	test('a real load still shows without a reason, or on a Task to do', () => {
		expect(
			blockedPanelMounted({ ...blocked, blockedReason: undefined, formStatus: 'loading' })
		).toBe(true);
		expect(blockedPanelMounted({ ...blocked, previewLocked: false, formStatus: 'loading' })).toBe(
			true
		);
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

describe('embed force-preview (stream /preview board)', () => {
	const available = {
		hasAddress: true,
		orgActionable: true,
		confirmRecap: false,
		justCompleted: false,
		submissionCount: 0,
		streamStatus: 'available'
	};

	test('forceLeafLocked locks any addressed leaf, including available', () => {
		expect(embedForcePreviewLocked({ forceLeafLocked: true, ...available })).toBe(true);
		expect(embedForcePreviewLocked({ forceLeafLocked: false, ...available })).toBe(false);
		expect(
			embedForcePreviewLocked({
				forceLeafLocked: true,
				hasAddress: false,
				orgActionable: false,
				confirmRecap: false,
				justCompleted: false,
				submissionCount: 0,
				streamStatus: 'locked'
			})
		).toBe(false);
	});

	test('embedShowsTaskPanel force-opens panel for every address', () => {
		expect(embedShowsTaskPanel({ forceLeafLocked: true, ...available })).toBe(true);
		expect(
			embedShowsTaskPanel({
				forceLeafLocked: true,
				hasAddress: false,
				orgActionable: true,
				confirmRecap: false,
				justCompleted: false,
				submissionCount: 0,
				streamStatus: 'available'
			})
		).toBe(false);
		expect(embedShowsTaskPanel({ forceLeafLocked: false, ...available })).toBe(true);
	});
});

describe('timeline-substep shell wiring', () => {
	test('one address host; body gate is showTaskPanel, not orgActionable-only mount', () => {
		const src = readFileSync(join(import.meta.dirname, 'timeline-substep.svelte'), 'utf8');
		expect(src).toContain('embedShowsTaskPanel');
		expect(src).toContain('embedForcePreviewLocked');
		expect(src).toContain('previewLocked');
		expect(src).not.toContain('timelineSubstepUsesEmbed');
		expect(src).toMatch(/\{#if address\}/);
		expect(src).toMatch(/\{#if showTaskPanel\}/);
		expect(src).not.toMatch(/const embed = \$derived\(!!\(substep\.orgActionable && address\)\)/);
		// Recap chrome lives in EmbeddedTaskPanel, not a second accordion body.
		expect(src).not.toMatch(/import ManyRecapDoneBand/);
		expect(src).not.toMatch(/import TimelineOnceRecap/);
		expect(src).toContain('m.substep_nothing_to_preview()');
		expect(src).not.toContain('No data form configured for this substep');
	});

	test('showDraft uses draftMarkVisible (Bozza-while-done law)', () => {
		const src = readFileSync(join(import.meta.dirname, 'timeline-substep.svelte'), 'utf8');
		expect(src).toContain('draftMarkVisible');
		expect(src).toContain("from './timeline-draft-mark.js'");
	});

	test('EmbeddedTaskPanel previewLocked mounts disabled form, not once-recap-only', () => {
		const src = readFileSync(join(import.meta.dirname, './embedded-task-panel.svelte'), 'utf8');
		expect(src).toContain('previewLocked');
		expect(src).toContain('substep-form-preview');
		expect(src).toContain('formDisabled');
		expect(src).toContain('omitSubmit={previewLocked || unsubmittable}');
		expect(src).toMatch(/!composerVisible && !previewLocked/);
	});
});

import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, test } from 'vitest';

import {
	applyPeerSubmissionCount,
	initialManyLand,
	initialManyLandChrome,
	planManyLandChrome,
	reduceManyLand,
	reduceManyLandChrome,
	showComposer,
	showDoneBand,
	type ManyLandChrome,
	type ManyLandSurface
} from './many-land.js';

describe('ManyLandSurface (Option C)', () => {
	test('empty land → empty-compose: form open, Done-band hidden', () => {
		const surface = initialManyLand({ submissionCount: 0, confirmRecap: false });
		expect(surface).toBe('empty-compose');
		expect(showComposer(surface)).toBe(true);
		expect(showDoneBand(surface)).toBe(false);
	});

	test('land with submissions (no stay) → composing: form open, Done-band visible', () => {
		const surface = initialManyLand({ submissionCount: 1, confirmRecap: false });
		expect(surface).toBe('composing');
		expect(showComposer(surface)).toBe(true);
		expect(showDoneBand(surface)).toBe(true);
	});

	test('stay confirmRecap land → done-band: Add only', () => {
		expect(initialManyLand({ submissionCount: 0, confirmRecap: true })).toBe('done-band');
		expect(initialManyLand({ submissionCount: 3, confirmRecap: true })).toBe('done-band');
		expect(showComposer('done-band')).toBe(false);
		expect(showDoneBand('done-band')).toBe(true);
	});

	test('commitSuccess closes composer before confirmRecap/submissions catch-up', () => {
		// Register remountForms race: progressive chrome refetch must not reopen
		// the form — mode is done-band, not inferred from manyEmpty.
		const afterCommit = reduceManyLand('composing', { type: 'commitSuccess' });
		expect(afterCommit).toBe('done-band');
		expect(showComposer(afterCommit)).toBe(false);
		expect(showDoneBand(afterCommit)).toBe(true);

		const fromEmpty = reduceManyLand('empty-compose', { type: 'commitSuccess' });
		expect(fromEmpty).toBe('done-band');
		expect(showComposer(fromEmpty)).toBe(false);
	});

	test('openComposer → composing: form open, Done-band stays', () => {
		const surface = reduceManyLand('done-band', { type: 'openComposer' });
		expect(surface).toBe('composing');
		expect(showComposer(surface)).toBe(true);
		expect(showDoneBand(surface)).toBe(true);
	});

	test('second stay: Commit from composing → done-band (Add then Commit)', () => {
		let surface: ManyLandSurface = 'done-band';
		surface = reduceManyLand(surface, { type: 'openComposer' });
		surface = reduceManyLand(surface, { type: 'commitSuccess' });
		expect(surface).toBe('done-band');
		expect(showComposer(surface)).toBe(false);
	});

	test('discard → empty-compose when N=0, else done-band', () => {
		expect(reduceManyLand('composing', { type: 'discard', submissionCount: 0 })).toBe(
			'empty-compose'
		);
		expect(reduceManyLand('composing', { type: 'discard', submissionCount: 2 })).toBe('done-band');
	});

	test('submissionsAppeared (peer first submit): empty-compose → composing, Done-band shows', () => {
		const surface = reduceManyLand('empty-compose', { type: 'submissionsAppeared' });
		expect(surface).toBe('composing');
		expect(showComposer(surface)).toBe(true);
		expect(showDoneBand(surface)).toBe(true);
	});

	test('submissionsAppeared is a no-op outside empty-compose', () => {
		expect(reduceManyLand('composing', { type: 'submissionsAppeared' })).toBe('composing');
		expect(reduceManyLand('done-band', { type: 'submissionsAppeared' })).toBe('done-band');
	});

	test('own Commit from empty-compose stays done-band even if submissionsAppeared lands after', () => {
		let surface: ManyLandSurface = 'empty-compose';
		surface = reduceManyLand(surface, { type: 'commitSuccess' });
		surface = reduceManyLand(surface, { type: 'submissionsAppeared' });
		expect(surface).toBe('done-band');
		expect(showComposer(surface)).toBe(false);
	});

	test('peer submissionsAppeared then own Commit ends done-band with composer closed', () => {
		let surface: ManyLandSurface = 'empty-compose';
		surface = reduceManyLand(surface, { type: 'submissionsAppeared' });
		expect(surface).toBe('composing');
		surface = reduceManyLand(surface, { type: 'commitSuccess' });
		expect(surface).toBe('done-band');
		expect(showComposer(surface)).toBe(false);
		expect(showDoneBand(surface)).toBe(true);
	});

	test('visibility is a pure function of mode (submissionsAppeared is the only peer empty→one exception)', () => {
		expect(showComposer('empty-compose')).toBe(true);
		expect(showComposer('composing')).toBe(true);
		expect(showComposer('done-band')).toBe(false);
		expect(showDoneBand('empty-compose')).toBe(false);
		expect(showDoneBand('composing')).toBe(true);
		expect(showDoneBand('done-band')).toBe(true);
	});
});

describe('ManyLandChrome expandDone', () => {
	test('initial land clears expandDone', () => {
		expect(initialManyLandChrome({ submissionCount: 0, confirmRecap: false })).toEqual({
			surface: 'empty-compose',
			expandDone: false
		});
		expect(initialManyLandChrome({ submissionCount: 2, confirmRecap: false }).expandDone).toBe(
			false
		);
		expect(initialManyLandChrome({ submissionCount: 0, confirmRecap: true }).expandDone).toBe(
			false
		);
	});

	test('submissionsAppeared sets expandDone only on empty-compose → composing', () => {
		const fromEmpty = reduceManyLandChrome(
			{ surface: 'empty-compose', expandDone: false },
			{ type: 'submissionsAppeared' }
		);
		expect(fromEmpty).toEqual({ surface: 'composing', expandDone: true });

		const fromComposing = reduceManyLandChrome(
			{ surface: 'composing', expandDone: false },
			{ type: 'submissionsAppeared' }
		);
		expect(fromComposing).toEqual({ surface: 'composing', expandDone: false });

		const fromDone = reduceManyLandChrome(
			{ surface: 'done-band', expandDone: false },
			{ type: 'submissionsAppeared' }
		);
		expect(fromDone).toEqual({ surface: 'done-band', expandDone: false });
	});

	test('expandDone is sticky until local land clears it', () => {
		let chrome: ManyLandChrome = { surface: 'empty-compose', expandDone: false };
		chrome = reduceManyLandChrome(chrome, { type: 'submissionsAppeared' });
		expect(chrome.expandDone).toBe(true);
		// No-op peer tick keeps sticky expand.
		chrome = reduceManyLandChrome(chrome, { type: 'submissionsAppeared' });
		expect(chrome).toEqual({ surface: 'composing', expandDone: true });

		expect(reduceManyLandChrome(chrome, { type: 'openComposer' }).expandDone).toBe(false);
		expect(reduceManyLandChrome(chrome, { type: 'commitSuccess' }).expandDone).toBe(false);
		expect(
			reduceManyLandChrome(chrome, { type: 'discard', submissionCount: 1 }).expandDone
		).toBe(false);
	});
});

describe('applyPeerSubmissionCount', () => {
	test('count 0 leaves chrome unchanged (same reference)', () => {
		const chrome: ManyLandChrome = { surface: 'empty-compose', expandDone: false };
		expect(applyPeerSubmissionCount(chrome, 0)).toBe(chrome);
	});

	test('count > 0 dispatches submissionsAppeared', () => {
		expect(
			applyPeerSubmissionCount({ surface: 'empty-compose', expandDone: false }, 1)
		).toEqual({ surface: 'composing', expandDone: true });
		const done: ManyLandChrome = { surface: 'done-band', expandDone: false };
		expect(applyPeerSubmissionCount(done, 2)).toBe(done);
		const composing: ManyLandChrome = { surface: 'composing', expandDone: true };
		expect(applyPeerSubmissionCount(composing, 3)).toBe(composing);
	});
});

describe('planManyLandChrome', () => {
	test('actionable composing: composer + done band; expand passes through', () => {
		expect(
			planManyLandChrome({ surface: 'composing', expandDone: true, orgActionable: true })
		).toEqual({
			composerVisible: true,
			doneBandVisible: true,
			expandDone: true,
			showAdd: false
		});
	});

	test('actionable done-band: Add only', () => {
		expect(
			planManyLandChrome({ surface: 'done-band', expandDone: false, orgActionable: true })
		).toEqual({
			composerVisible: false,
			doneBandVisible: true,
			expandDone: false,
			showAdd: true
		});
	});

	test('locked leaf (!orgActionable): no composer / Add; surface still drives done band', () => {
		expect(
			planManyLandChrome({ surface: 'composing', expandDone: true, orgActionable: false })
		).toEqual({
			composerVisible: false,
			doneBandVisible: true,
			expandDone: true,
			showAdd: false
		});
		expect(
			planManyLandChrome({ surface: 'empty-compose', expandDone: false, orgActionable: false })
		).toEqual({
			composerVisible: false,
			doneBandVisible: false,
			expandDone: false,
			showAdd: false
		});
	});
});

describe('embedded-task-panel many land surface', () => {
	test('dispatches reduceManyLandChrome on Commit / Add / Discard; lands via initialManyLandChrome', () => {
		const panel = readFileSync(join(import.meta.dirname, 'embedded-task-panel.svelte'), 'utf8');
		expect(panel).toContain("from './many-land.js'");
		expect(panel).toContain('manyChrome');
		expect(panel).toContain('initialManyLandChrome');
		expect(panel).toContain('reduceManyLandChrome');
		expect(panel).toContain('planManyLandChrome');
		expect(panel).toContain('landPlan');
		expect(panel).toContain('ManyRecapDoneBand');
		expect(panel).toContain('formActive={composerVisible}');
		expect(panel).toContain('expandDone={landPlan.expandDone}');
		expect(panel).toContain('landPlan.showAdd');
		expect(panel).toContain('orgActionable');
		expect(panel).not.toContain('holdComposerClosed');
		expect(panel).not.toContain('composerOpen');
		expect(panel).not.toContain('embed-many-new-entry-title');
		expect(panel).not.toContain('embed_many_new_entry');
		expect(panel).not.toContain('expandDoneBand');
		expect(panel).not.toMatch(/expandDone\s*=\s*false/);
		expect(panel).toContain('applyPeerSubmissionCount');
		expect(panel).toMatch(
			/\$effect\(\(\) => \{[\s\S]*applyPeerSubmissionCount\(manyChrome, submissions\.length\)/
		);
		expect(panel).toMatch(
			/function openComposer\(\)[\s\S]*reduceManyLandChrome\(manyChrome, \{ type: 'openComposer' \}\)/
		);
		expect(panel).toMatch(
			/function onFormCommitted\([\s\S]*reduceManyLandChrome\(manyChrome, \{ type: 'commitSuccess' \}\)/
		);
		expect(panel).toMatch(/function discardComposer\(\)[\s\S]*type: 'discard'/);
		// Non-actionable stay land: Done-band only (no Add / composer region).
		expect(panel).toMatch(/\{#if orgActionable\}[\s\S]*embed-composer-region/);
	});
});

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
	stayAftermath,
	stayConfirmSurface,
	type ManyLandChrome,
	type ManyLandSurface
} from './commit-stay-recap.js';

describe('stayConfirmSurface', () => {
	test('submitMany stay lands on many-recap', () => {
		expect(stayConfirmSurface(true)).toBe('many-recap');
	});

	test('once stay lands on done/recap surface', () => {
		expect(stayConfirmSurface(false)).toBe('once-recap');
	});
});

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

describe('stayAftermath', () => {
	test('submitMany stay refreshes form bundles and lands on many-recap', () => {
		expect(stayAftermath(true)).toEqual({
			confirmSurface: 'many-recap',
			refreshForms: true,
			clearUnderFormLinks: true
		});
	});

	test('once stay keeps Form behind once-recap (timeline refresh is session.domainChanged)', () => {
		expect(stayAftermath(false)).toEqual({
			confirmSurface: 'once-recap',
			refreshForms: false,
			clearUnderFormLinks: true
		});
	});

	test('stay always clears under-form HttpLinkStrip (links live on recap tables)', () => {
		expect(stayAftermath(true).clearUnderFormLinks).toBe(true);
		expect(stayAftermath(false).clearUnderFormLinks).toBe(true);
	});
});

describe('org-timeline stay wires clearUnderFormLinks', () => {
	test('onCommitted stay path clears session leave links before recap', () => {
		const timeline = readFileSync(join(import.meta.dirname, 'org-timeline.svelte'), 'utf8');
		expect(timeline).toContain('aftermath.clearUnderFormLinks');
		expect(timeline).toContain('orgSession.clearLinksStay()');
	});
});

describe('embedded-task-panel many land surface', () => {
	test('dispatches reduceManyLandChrome on Commit / Add / Discard; lands via initialManyLandChrome', () => {
		const panel = readFileSync(join(import.meta.dirname, 'embedded-task-panel.svelte'), 'utf8');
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

describe('many-recap done band form-active chrome', () => {
	test('collapses Done(N) only while formActive with rows; muted follows formActive', () => {
		const band = readFileSync(join(import.meta.dirname, 'many-recap-done-band.svelte'), 'utf8');
		expect(band).toContain('formActive');
		expect(band).toContain('collapseDone');
		expect(band).toContain('embed_many_done_count');
		expect(band).toContain('embed-many-done-count');
		expect(band).toContain('Collapsible.Root');
		expect(band).toContain('expandDone');
		// Peer expand waits for Recap rows (plain table when !formActive / rowCount 0).
		expect(band).toMatch(/doneOpen\s*=\s*\$derived\(expandDone\s*&&\s*rowCount\s*>\s*0\)/);
		expect(band).toContain('bind:open={doneOpen}');
		expect(band).toContain('many-recap-done-collapse');
		expect(band).toContain('many-recap-done-collapse-trigger');
		expect(band).toContain('many-recap-done-collapse-content');
		expect(band).not.toContain('pb-3');
		expect(band).toContain('many-recap-muted-shell');
		expect(band).toContain('border border-border');
		expect(band).toContain('@lucide/svelte/icons/check');
		expect(band).toContain('bg-muted/60');
		expect(band).not.toContain('border-0 border-b');
		expect(band).toContain('muted={true}');
		expect(band).toContain('shell={false}');
		expect(band).toContain('muted={formActive}');

		const recap = readFileSync(join(import.meta.dirname, 'timeline-many-recap.svelte'), 'utf8');
		expect(recap).toContain('muted');
		expect(recap).toContain('shell');
		expect(recap).toContain('many-recap-muted-shell');
		expect(recap).toContain('{muted}');
	});

	test('Done(N) CSS insets scroll host; no pad-on-scroll, overlays, bar, or mask', () => {
		const css = readFileSync(join(import.meta.dirname, './org-timeline.css'), 'utf8');
		expect(css).toContain('--many-recap-done-pad-x');
		/* Plain recap sits in the embed body pad: no negative-margin breakout. */
		expect(css).not.toMatch(/--org-embed-pad-x\)\s*\*\s*-2/);
		expect(css).toMatch(
			/\.many-recap-done-collapse-trigger\s*\{[^}]*padding-inline:\s*var\(--many-recap-done-pad-x\)/s
		);
		expect(css).toMatch(
			/\.many-recap-done-collapse-content\s+\.many-recap-table-scroll\s*\{[^}]*margin-inline:\s*var\(--many-recap-done-pad-x\)/s
		);
		expect(css).toMatch(
			/\.many-recap-done-collapse-content\s+\.many-recap-table-scroll\s*\{[^}]*padding-block:\s*calc\(var\(--spacing\)\s*\*\s*3\)/s
		);
		expect(css).toMatch(
			/\.many-recap-done-collapse-content\s+\.many-recap-table-scroll\s*\{[^}]*scrollbar-gutter:\s*auto/s
		);
		expect(css).not.toMatch(
			/\.many-recap-done-collapse-content\s+\.many-recap-table-scroll\s*\{[^}]*padding-inline:\s*var\(--many-recap-done-pad-x\)/s
		);
		expect(css).not.toMatch(/\.many-recap-done-collapse::before/);
		expect(css).not.toMatch(/\.many-recap-done-collapse::after/);
		expect(css).not.toMatch(/mask-image:\s*var\(--many-recap-done-gutter-mask\)/);
		expect(css).not.toMatch(/many-recap-edge-start/);
		expect(css).not.toMatch(/many-recap-edge-end/);
		expect(css).not.toContain('many-recap-highlight-host');
		expect(css).not.toContain('many-recap-just-completed-bar');
		expect(css).not.toContain('--many-recap-bar-');
		expect(css).not.toContain('many-recap-cell');
		expect(css).toMatch(
			/tbody\s+tr\[data-just-completed\]\s*\{[^}]*background-color:\s*color-mix\(in srgb, var\(--primary\)/s
		);
		expect(css).toMatch(
			/tbody\s+tr\s*\{[^}]*transition:\s*background-color\s+var\(--many-recap-wash-ms\)/s
		);

		const recapHost = readFileSync(join(import.meta.dirname, 'timeline-many-recap.svelte'), 'utf8');
		expect(recapHost).toContain('board-many-recap');
		expect(recapHost).toContain('many-recap-table-scroll');
		/* Slice 1: overflow-x on host; CSS keeps scrollbar theming only. */
		expect(recapHost).toContain('overflow-x-auto');
		expect(css).not.toMatch(/\.many-recap-table-scroll\s*\{[^}]*overflow-x:\s*auto/s);
		/* th/td weight lives on ManySubmissionsTable (font-semibold / font-normal). */
		expect(css).not.toMatch(/\.embed-many-recap-band\s+th\s*\{[^}]*font-weight:/s);
		expect(css).not.toMatch(/\.embed-many-recap-band\s+td\s*\{[^}]*font-weight:/s);
		/* Trigger vertical pad is host py-2; CSS only owns --many-recap-done-pad-x. */
		expect(css).not.toMatch(/\.many-recap-done-collapse-trigger\s*\{[^}]*padding-block:/s);

		const table = readFileSync(
			join(import.meta.dirname, '../many-submissions-table.svelte'),
			'utf8'
		);
		expect(table).not.toContain('many-recap-table-scroll');
		expect(table).not.toContain('many-recap-highlight-host');
		expect(table).not.toContain('many-recap-just-completed-bar');
		expect(table).not.toContain('many-recap-cell');
		expect(table).not.toContain('edgePad');
		expect(table).not.toContain('pl-0');
		expect(table).not.toContain('pr-0');
		expect(table).toContain('px-2');
		expect(table).toContain('font-semibold');
		expect(table).toContain('font-normal');
		expect(table).not.toContain('many-recap-edge-start');
		expect(table).not.toContain('many-recap-edge-end');
		expect(table).not.toContain('data-just-completed-fade');
		expect(table).toContain("data-just-completed={emphasize ? '1' : undefined}");
		expect(table).toContain('claimJustCompletedWash');
	});
});

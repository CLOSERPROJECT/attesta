import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, test } from 'vitest';

import { manyChrome, stayAftermath, stayConfirmSurface } from './commit-stay-recap.js';

describe('stayConfirmSurface', () => {
	test('submitMany stay lands on many-recap', () => {
		expect(stayConfirmSurface(true)).toBe('many-recap');
	});

	test('once stay lands on done/recap surface', () => {
		expect(stayConfirmSurface(false)).toBe('once-recap');
	});
});

describe('manyChrome (always-open submit-many)', () => {
	const mounted = { provisionalJob: false, jobInstanceId: 'NIR-1' } as const;

	test('0 submissions + actionable → form only, no band', () => {
		expect(manyChrome({ submissionCount: 0, orgActionable: true, ...mounted })).toEqual({
			composerVisible: true,
			doneBandVisible: false,
			formActive: true
		});
	});

	test('≥1 submission + actionable → band + form (no + New gate)', () => {
		expect(manyChrome({ submissionCount: 1, orgActionable: true, ...mounted })).toEqual({
			composerVisible: true,
			doneBandVisible: true,
			formActive: true
		});
		expect(manyChrome({ submissionCount: 3, orgActionable: true, ...mounted })).toEqual({
			composerVisible: true,
			doneBandVisible: true,
			formActive: true
		});
	});

	test('done / non-actionable → no live form; band only when rows exist on mounted Job', () => {
		expect(manyChrome({ submissionCount: 0, orgActionable: false, ...mounted })).toEqual({
			composerVisible: false,
			doneBandVisible: false,
			formActive: false
		});
		expect(manyChrome({ submissionCount: 2, orgActionable: false, ...mounted })).toEqual({
			composerVisible: false,
			doneBandVisible: true,
			formActive: false
		});
	});

	test('provisional or empty jobInstanceId → never show Done band', () => {
		expect(
			manyChrome({
				submissionCount: 2,
				orgActionable: true,
				provisionalJob: true,
				jobInstanceId: ''
			})
		).toEqual({ composerVisible: true, doneBandVisible: false, formActive: true });
		expect(
			manyChrome({
				submissionCount: 2,
				orgActionable: true,
				provisionalJob: false,
				jobInstanceId: ''
			})
		).toEqual({ composerVisible: true, doneBandVisible: false, formActive: true });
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

	test('onCommitted parks same-task mint adopt as stay (not advance)', () => {
		const timeline = readFileSync(join(import.meta.dirname, 'org-timeline.svelte'), 'utf8');
		expect(timeline).toContain('isSameTaskMintAdopt');
		expect(timeline).toMatch(
			/isSameTaskMintAdopt[\s\S]*notifyOwnMoved\(nextAddr, 'stay'/
		);
		expect(timeline).toMatch(/isSameTaskMintAdopt[\s\S]*markConfirmRecap\(nextAddr\)/);
	});
});

describe('embedded-task-panel soft remount without key', () => {
	test('passes draftGeneration to TaskForm; no {#key} remount', () => {
		const panel = readFileSync(join(import.meta.dirname, 'embedded-task-panel.svelte'), 'utf8');
		expect(panel).toContain('draftGeneration={entry?.draftGeneration ?? 0}');
		expect(panel).not.toMatch(/\{#key[^}]*draftGeneration/);
	});
});

describe('embedded-task-panel many chrome', () => {
	test('always-open form when actionable; Discard when dirty; no + New', () => {
		const panel = readFileSync(join(import.meta.dirname, 'embedded-task-panel.svelte'), 'utf8');
		expect(panel).toContain('manyChrome');
		expect(panel).toContain('ManyRecapDoneBand');
		expect(panel).toContain('formActive={chrome.formActive}');
		expect(panel).toContain('provisionalJob: address.provisionalJob');
		expect(panel).toContain('jobInstanceId: address.jobInstanceId');
		expect(panel).toContain('draftDirty');
		expect(panel).toContain('resetComposerDraft');
		expect(panel).toContain('submitMany && draftDirty ? discardAction');
		expect(panel).not.toContain('manySurface');
		expect(panel).not.toContain('ManyLandSurface');
		expect(panel).not.toContain('reduceManyLand');
		expect(panel).not.toContain('initialManyLand');
		expect(panel).not.toContain('openComposer');
		expect(panel).not.toContain('embed-composer-open');
		expect(panel).not.toContain('embed_composer_add');
		expect(panel).not.toContain('holdComposerClosed');
		expect(panel).not.toContain('composerOpen');
		expect(panel).not.toContain('embed-many-new-entry-title');
		expect(panel).not.toContain('embed_many_new_entry');
		expect(panel).toMatch(/function discardComposer\(\)[\s\S]*resetComposerDraft/);
		// Chrome owns provisional/id band gate and orgActionable composer gate.
		expect(panel).not.toMatch(/doneBandVisible && !address\.provisionalJob/);
		expect(panel).toMatch(/\{#if composerVisible\}[\s\S]*embed-composer-region/);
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
		/* Paged Done(N) uses table.total, not the current page's rows.length. */
		expect(band).toContain('table?.total');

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

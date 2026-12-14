import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { describe, expect, test } from 'vitest';

import {
	DIALOG_CARD_DARK,
	DIALOG_CARD_LIGHT,
	GUEST_COMPACT_PAGE_PAD,
	GUEST_TIMELINE_BOTTOM_SPACER,
	HOST_BLEED_MARGINS,
	HOST_BLEED_READY_SELECTOR,
	PREVIEW_EMBED_ATTR,
	PREVIEW_EMBED_BACKGROUND_REMAP,
	hostBleedReadyCss,
	isPreviewEmbedPath,
	previewEmbedFoucCss
} from './preview-embed-canvas.js';

const here = dirname(fileURLToPath(import.meta.url));
const appRoot = join(here, '../..');
const repoRoot = join(here, '../../..');

describe('preview embed path + attr', () => {
	test('isPreviewEmbedPath matches /preview routes', () => {
		expect(isPreviewEmbedPath('/app/s/preview')).toBe(true);
		expect(isPreviewEmbedPath('/app/s/preview/')).toBe(true);
		expect(isPreviewEmbedPath('/app/s/play')).toBe(false);
		expect(isPreviewEmbedPath('/preview-board')).toBe(false);
	});
});

describe('dialog --card tokens through EmbedCanvas', () => {
	test('layout.css remaps --background to --card and holds dialog card hexes', () => {
		const css = readFileSync(join(appRoot, 'src/routes/layout.css'), 'utf8');
		expect(css).toMatch(
			new RegExp(
				`html\\[${PREVIEW_EMBED_ATTR}\\]\\s*\\{[^}]*${PREVIEW_EMBED_BACKGROUND_REMAP.replace(
					/[.*+?^${}()|[\]\\]/g,
					'\\$&'
				)}`,
				's'
			)
		);
		expect(css).toMatch(new RegExp(`--card:\\s*${DIALOG_CARD_LIGHT}\\b`));
		expect(css).toMatch(new RegExp(`--card:\\s*${DIALOG_CARD_DARK}\\b`));
	});

	test('app.html FOUC matches generator output (dialog --card, not page background)', () => {
		const html = readFileSync(join(appRoot, 'src/app.html'), 'utf8');
		expect(html).toContain(`root.setAttribute('${PREVIEW_EMBED_ATTR}'`);
		expect(html).toContain(`/\\/preview\\/?$/.test(location.pathname)`);
		const fouc = previewEmbedFoucCss();
		for (const line of fouc.split('\n')) {
			expect(html).toContain(line.trim());
		}
		expect(html).not.toMatch(
			new RegExp(
				`html\\[${PREVIEW_EMBED_ATTR}\\][^\\{]*\\{[^}]*background-color:\\s*transparent`,
				's'
			)
		);
	});
});

describe('host bleed contract', () => {
	test('stream.css ready-state negative margins match EmbedCanvas recipe', () => {
		const css = readFileSync(join(repoRoot, 'web/src/styles/pages/stream.css'), 'utf8');
		expect(css).toContain(HOST_BLEED_READY_SELECTOR);
		expect(css).toContain(`margin-top: ${HOST_BLEED_MARGINS.top}`);
		expect(css).toContain(`margin-inline: ${HOST_BLEED_MARGINS.inline}`);
		expect(css).toContain(`margin-bottom: ${HOST_BLEED_MARGINS.bottom}`);
		const fragment = hostBleedReadyCss();
		for (const line of fragment.split('\n')) {
			expect(css).toContain(line.trim());
		}
	});
});

describe('guest pad contract', () => {
	test('org-timeline wires compact pad + bottom spacer from EmbedCanvas', () => {
		const svelte = readFileSync(
			join(appRoot, 'src/lib/org/timeline/org-timeline.svelte'),
			'utf8'
		);
		expect(svelte).toMatch(/from ['"]#?\.?\.?\/?.*preview-embed-canvas/);
		expect(svelte).toContain('GUEST_COMPACT_PAGE_PAD');
		expect(svelte).toContain('GUEST_TIMELINE_BOTTOM_SPACER');
		expect(svelte).not.toContain(`'${GUEST_COMPACT_PAGE_PAD}'`);
		expect(svelte).not.toContain(`'${GUEST_TIMELINE_BOTTOM_SPACER}'`);
	});

	test('compact pad / spacer token shapes stay stable', () => {
		expect(GUEST_COMPACT_PAGE_PAD).toBe('px-4 pb-4');
		expect(GUEST_TIMELINE_BOTTOM_SPACER).toBe('pb-[80dvh]');
	});
});

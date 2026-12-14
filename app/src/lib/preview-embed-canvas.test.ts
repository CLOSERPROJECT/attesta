import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { describe, expect, test } from 'vitest';

/**
 * Stream View dialog (.dialog-card) uses Attesta --card.
 * Preview iframe /app/{stream}/preview must paint the same canvas (body uses --background).
 * Independent literals = web tokens / dialog --card (not derived from layout.css alone).
 */
const DIALOG_CARD_LIGHT = '#fff';
const DIALOG_CARD_DARK = '#1d1f2b';

const here = dirname(fileURLToPath(import.meta.url));
const appRoot = join(here, '../..');

describe('preview embed canvas matches dialog --card', () => {
	test('layout.css remaps --background to --card under data-preview-embed', () => {
		const css = readFileSync(join(appRoot, 'src/routes/layout.css'), 'utf8');
		expect(css).toMatch(
			/html\[data-preview-embed\]\s*\{[^}]*--background:\s*var\(--card\);/s
		);
		expect(css).toMatch(new RegExp(`--card:\\s*${DIALOG_CARD_LIGHT}\\b`));
		expect(css).toMatch(new RegExp(`--card:\\s*${DIALOG_CARD_DARK}\\b`));
	});

	test('app.html FOUC paints dialog --card for preview embed (not page --background)', () => {
		const html = readFileSync(join(appRoot, 'src/app.html'), 'utf8');
		expect(html).toContain("root.setAttribute('data-preview-embed'");
		expect(html).toMatch(
			new RegExp(
				`html\\[data-preview-embed\\]\\s*\\{[^}]*background-color:\\s*${DIALOG_CARD_LIGHT}`,
				's'
			)
		);
		expect(html).toMatch(
			new RegExp(
				`html\\[data-preview-embed\\]\\.dark\\s*\\{[^}]*background-color:\\s*${DIALOG_CARD_DARK}`,
				's'
			)
		);
		expect(html).not.toMatch(
			/html\[data-preview-embed\][^\{]*\{[^}]*background-color:\s*transparent/s
		);
	});
});

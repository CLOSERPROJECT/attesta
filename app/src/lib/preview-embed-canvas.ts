/**
 * EmbedCanvas: shared contract for Org stream View preview (dialog host ↔ /preview guest).
 * Dialog `--card` FOUC, host ready-state bleed, and guest compact page pad live here —
 * consumers (app.html, layout.css, stream.css, org-timeline) are checked against this module.
 */

/** Attesta .dialog-card --card (layout.css :root / .dark). */
export const DIALOG_CARD_LIGHT = '#fff';
export const DIALOG_CARD_DARK = '#1d1f2b';

export const PREVIEW_EMBED_ATTR = 'data-preview-embed';

/** Pathname ends with `/preview` (optional trailing slash). */
export function isPreviewEmbedPath(pathname: string): boolean {
	return /\/preview\/?$/.test(pathname);
}

/**
 * Blocking FOUC rules for preview embed: paint dialog --card, not page --background.
 * Keep `app.html` `<style>` in sync — tests assert this string ⊆ app.html.
 */
export function previewEmbedFoucCss(
	light: string = DIALOG_CARD_LIGHT,
	dark: string = DIALOG_CARD_DARK
): string {
	return [
		`html[${PREVIEW_EMBED_ATTR}] {`,
		`\tbackground-color: ${light};`,
		`}`,
		`html[${PREVIEW_EMBED_ATTR}].dark {`,
		`\tbackground-color: ${dark};`,
		`}`
	].join('\n');
}

/** layout.css remap under data-preview-embed (body uses --background). */
export const PREVIEW_EMBED_BACKGROUND_REMAP = '--background: var(--card);';

/**
 * Host iframe full-bleed when ready: cancel dialog body padding
 * (space-2 top, space-4 inline + bottom).
 */
export const HOST_BLEED_READY_SELECTOR =
	'.stream-preview-body--iframe[data-preview-state="ready"]' as const;

export const HOST_BLEED_MARGINS = {
	top: 'calc(-1 * var(--space-2))',
	inline: 'calc(-1 * var(--space-4))',
	bottom: 'calc(-1 * var(--space-4))'
} as const;

/** CSS fragment `stream.css` must contain for ready-state bleed. */
export function hostBleedReadyCss(): string {
	return [
		`${HOST_BLEED_READY_SELECTOR} {`,
		`  margin-top: ${HOST_BLEED_MARGINS.top};`,
		`  margin-inline: ${HOST_BLEED_MARGINS.inline};`,
		`  margin-bottom: ${HOST_BLEED_MARGINS.bottom};`,
		`}`
	].join('\n');
}

/**
 * Guest compact page pad when `chrome.compactPagePad` (presentation owns *when*).
 * Play boot keeps its own inset classes.
 */
export const GUEST_COMPACT_PAGE_PAD = 'px-4 pb-4';

/** Extra scroll pad under the timeline list when `chrome.timelineBottomSpacer`. */
export const GUEST_TIMELINE_BOTTOM_SPACER = 'pb-[80dvh]';

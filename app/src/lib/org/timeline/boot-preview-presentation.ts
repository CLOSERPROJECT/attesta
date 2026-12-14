import type { TaskAddress } from '../task-address.js';
import { leafAddressesFromVisibleSteps } from './timeline-preview-bodies.js';
import type { VisibleStep } from './timeline-model.svelte.js';

/** Chrome / layout flags for locked blueprint browse (`/preview`). */
export type BootPreviewChrome = {
	/** Page uses compact H+bottom pad (no top / sm inset). */
	compactPagePad: boolean;
	stickyToolbar: boolean;
	/** Non-preview toolbar content inset (`px-4 sm:px-0`). */
	toolbarContentInset: boolean;
	showBack: boolean;
	showStreamEyebrow: boolean;
	/** When false, hide Show-all even if instance presentation would show it. */
	allowShowAllFilter: boolean;
	/** Extra scroll pad under the timeline list. */
	timelineBottomSpacer: boolean;
	/** `data-board-preview="1"` on the page root. */
	markBoardPreview: boolean;
};

/**
 * SPA BootPreview presentation policy: nest open, leaf lock, body preload, autofocus, chrome.
 * Server `expandAllTimelineNests` remains a DTO projection convenience — not this policy.
 */
export type BootPreviewPresentation = {
	readonly active: boolean;
	/** Nest initially open: preview forces open; otherwise honor DTO `expanded`. */
	nestInitiallyOpen(dtoExpanded: boolean | undefined): boolean;
	/** Lock every addressed leaf form (`data-preview-locked`). */
	readonly forceLeafLocked: boolean;
	/** Force show-all projection while preview is active. */
	readonly forceShowAll: boolean;
	/** Skip sole-actionable autofocus / `applyLoadPolicy`. */
	readonly skipSoleActionableAutofocus: boolean;
	/** Suppress actionable chrome on leaves (Add / composer). */
	orgActionable(raw: boolean): boolean;
	formPreloadAddresses(opts: {
		visibleSteps: VisibleStep[];
		actionableAddresses: readonly TaskAddress[];
	}): TaskAddress[];
	readonly chrome: BootPreviewChrome;
};

const playChrome: BootPreviewChrome = {
	compactPagePad: false,
	stickyToolbar: false,
	toolbarContentInset: true,
	showBack: true,
	showStreamEyebrow: true,
	allowShowAllFilter: true,
	timelineBottomSpacer: true,
	markBoardPreview: false
};

const previewChrome: BootPreviewChrome = {
	compactPagePad: true,
	stickyToolbar: true,
	toolbarContentInset: false,
	showBack: false,
	showStreamEyebrow: false,
	allowShowAllFilter: false,
	timelineBottomSpacer: false,
	markBoardPreview: true
};

const playPresentation: BootPreviewPresentation = {
	active: false,
	nestInitiallyOpen: (dtoExpanded) => Boolean(dtoExpanded),
	forceLeafLocked: false,
	forceShowAll: false,
	skipSoleActionableAutofocus: false,
	orgActionable: (raw) => raw,
	formPreloadAddresses: ({ actionableAddresses }) => [...actionableAddresses],
	chrome: playChrome
};

const previewPresentation: BootPreviewPresentation = {
	active: true,
	nestInitiallyOpen: () => true,
	forceLeafLocked: true,
	forceShowAll: true,
	skipSoleActionableAutofocus: true,
	orgActionable: () => false,
	formPreloadAddresses: ({ visibleSteps }) => leafAddressesFromVisibleSteps(visibleSteps),
	chrome: previewChrome
};

/** BootPreview locked-blueprint policy when `kind === 'preview'`; Play boot/instance unchanged. */
export function bootPreviewPresentation(kind: 'boot' | 'preview' | 'instance'): BootPreviewPresentation {
	return kind === 'preview' ? previewPresentation : playPresentation;
}

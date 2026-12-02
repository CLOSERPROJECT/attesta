export type ScrollFormIntoViewOpts = {
	/** Top of the visual viewport (default: visualViewport.offsetTop / 0). */
	viewportTop?: number;
	/** Bottom of the visual viewport (default: visualViewport bottom / innerHeight). */
	viewportBottom?: number;
	/** Extra top occlusion (sticky/fixed chrome). Default: measured from DOM. */
	topInset?: number;
	/** Bottom margin so the form is not flush against the edge. */
	margin?: number;
	scrollBy?: (deltaY: number) => void;
};

function defaultViewport(): { top: number; bottom: number } {
	const vv = window.visualViewport;
	if (vv) return { top: vv.offsetTop, bottom: vv.offsetTop + vv.height };
	return { top: 0, bottom: window.innerHeight };
}

/** Sticky/fixed chrome covering the top of the viewport (nav, stuck nest summaries). */
export function readTopOcclusion(el: HTMLElement): number {
	let inset = 0;
	const page = el.closest('.org-timeline-page');
	const candidates: Element[] = [];
	if (page) {
		candidates.push(
			...page.querySelectorAll(
				'.stream-timeline-step-summary, .stream-timeline-row-summary, .substep-accordion-summary'
			)
		);
	}
	const nav = document.querySelector('[data-testid="org-nav"]');
	if (nav) candidates.push(nav);

	for (const node of candidates) {
		if (!(node instanceof HTMLElement)) continue;
		const pos = getComputedStyle(node).position;
		if (pos !== 'sticky' && pos !== 'fixed') continue;
		const r = node.getBoundingClientRect();
		if (r.bottom <= 0) continue;
		if (r.top < 8 && r.bottom > inset) inset = r.bottom;
	}
	return inset;
}

function scrollParent(el: HTMLElement): HTMLElement | null {
	let node: HTMLElement | null = el.parentElement;
	while (node) {
		const { overflowY } = getComputedStyle(node);
		const scrollable = overflowY === 'auto' || overflowY === 'scroll' || overflowY === 'overlay';
		if (scrollable && node.scrollHeight > node.clientHeight + 1) return node;
		node = node.parentElement;
	}
	return null;
}

function defaultScrollBy(el: HTMLElement, deltaY: number): void {
	const parent = scrollParent(el);
	if (parent) {
		parent.scrollTop += deltaY;
		return;
	}
	window.scrollBy({ top: deltaY, behavior: 'instant' });
}

/**
 * Instantly scroll so `el` sits fully in the usable viewport (below sticky chrome)
 * when it is shorter than that area. If taller, pin its top under the occlusion.
 */
export function scrollFormIntoView(el: HTMLElement, opts: ScrollFormIntoViewOpts = {}): void {
	const viewportTop =
		opts.viewportTop ?? defaultViewport().top;
	const viewportBottom =
		opts.viewportBottom ?? defaultViewport().bottom;
	const topInset =
		opts.topInset !== undefined ? opts.topInset : readTopOcclusion(el);
	const margin = opts.margin ?? 8;
	const usableTop = viewportTop + topInset;
	const usableBottom = viewportBottom;
	const usableHeight = usableBottom - usableTop;
	const scrollBy = opts.scrollBy ?? ((dy: number) => defaultScrollBy(el, dy));

	const rect = el.getBoundingClientRect();

	if (rect.height > usableHeight - margin) {
		const delta = rect.top - (usableTop + margin);
		if (Math.abs(delta) > 1) scrollBy(delta);
		return;
	}

	let delta = 0;
	if (rect.bottom > usableBottom - margin) {
		delta = rect.bottom - (usableBottom - margin);
	} else if (rect.top < usableTop + margin) {
		delta = rect.top - (usableTop + margin);
	}
	if (Math.abs(delta) > 1) scrollBy(delta);
}

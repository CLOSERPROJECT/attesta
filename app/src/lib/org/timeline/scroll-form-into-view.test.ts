import { describe, expect, test, vi } from 'vitest';

import { scrollFormIntoView } from './scroll-form-into-view.js';

function fakeEl(rect: { top: number; bottom: number; height: number }): HTMLElement {
	return {
		getBoundingClientRect: () => ({
			...rect,
			left: 0,
			right: 100,
			width: 100,
			x: 0,
			y: rect.top,
			toJSON: () => ({})
		}),
		parentElement: null
	} as unknown as HTMLElement;
}

describe('scrollFormIntoView', () => {
	test('no-op when fully visible in usable viewport', () => {
		const scrollBy = vi.fn();
		const el = fakeEl({ top: 120, bottom: 420, height: 300 });
		scrollFormIntoView(el, {
			viewportTop: 0,
			viewportBottom: 800,
			topInset: 0,
			scrollBy
		});
		expect(scrollBy).not.toHaveBeenCalled();
	});

	test('bottom clipped → scroll down by exact overflow', () => {
		const scrollBy = vi.fn();
		const el = fakeEl({ top: 500, bottom: 900, height: 400 });
		scrollFormIntoView(el, {
			viewportTop: 0,
			viewportBottom: 800,
			topInset: 0,
			margin: 0,
			scrollBy
		});
		expect(scrollBy).toHaveBeenCalledWith(100);
	});

	test('accounts for sticky top inset when fitting', () => {
		const scrollBy = vi.fn();
		// Form fits under sticky (56) + viewport 800, but bottom sticks out
		const el = fakeEl({ top: 400, bottom: 820, height: 420 });
		scrollFormIntoView(el, {
			viewportTop: 0,
			viewportBottom: 800,
			topInset: 56,
			margin: 0,
			scrollBy
		});
		expect(scrollBy).toHaveBeenCalledWith(20);
	});

	test('top clipped under sticky → scroll up', () => {
		const scrollBy = vi.fn();
		const el = fakeEl({ top: 40, bottom: 340, height: 300 });
		scrollFormIntoView(el, {
			viewportTop: 0,
			viewportBottom: 800,
			topInset: 56,
			margin: 0,
			scrollBy
		});
		expect(scrollBy).toHaveBeenCalledWith(-16);
	});

	test('taller than usable → pin top under inset', () => {
		const scrollBy = vi.fn();
		const el = fakeEl({ top: 200, bottom: 1100, height: 900 });
		scrollFormIntoView(el, {
			viewportTop: 0,
			viewportBottom: 800,
			topInset: 56,
			margin: 0,
			scrollBy
		});
		expect(scrollBy).toHaveBeenCalledWith(144);
	});
});

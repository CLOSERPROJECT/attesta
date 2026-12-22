import { afterEach, describe, expect, test, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';

import EndedNotice from './ended-notice.svelte';

const outcome = {
	label: 'Respinto',
	reason: 'wet',
	by: 'Olga B.',
	at: '2026-12-22T09:00:00Z',
	atHuman: ''
};

describe('ended notice on screen', () => {
	afterEach(() => {
		vi.restoreAllMocks();
	});

	test.each([
		[true, 1],
		[false, 0]
	])('scrolls into view only after the own act (%s)', async (reveal, times) => {
		const scrolled = vi.spyOn(window, 'scrollBy').mockImplementation(() => {});
		const screen = await render(EndedNotice, { reveal });
		// Far below the viewport, so bringing it into view has to scroll.
		screen.container.style.marginTop = '200vh';
		await screen.rerender({ outcome });
		await expect.element(screen.getByRole('status')).toHaveTextContent('Respinto');
		expect(scrolled).toHaveBeenCalledTimes(times);
	});
});

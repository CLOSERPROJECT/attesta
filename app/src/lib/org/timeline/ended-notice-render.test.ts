import { render } from 'svelte/server';
import { describe, expect, test } from 'vitest';

import * as m from '#lib/paraglide/messages.js';

import EndedNotice from './ended-notice.svelte';

describe('ended notice', () => {
	test('keeps an empty live region mounted while the work has not ended', () => {
		const html = render(EndedNotice, { props: {} }).body;
		expect(html).toContain('role="status"');
		expect(html).not.toContain('<section');
	});

	test('shows the outcome as authored, the reason with its lines, who and that no Passport comes', () => {
		const html = render(EndedNotice, {
			props: {
				outcome: {
					label: 'Respinto',
					reason: 'wet\ncardboard',
					by: 'Olga B.',
					at: '2026-12-22T09:00:00Z',
					atHuman: ''
				}
			}
		}).body;
		expect(html).toContain('Respinto');
		expect(html).toContain('wet\ncardboard');
		expect(html).toContain('whitespace-pre-wrap');
		expect(html).toContain('Olga B.');
		expect(html).toContain(m.ended_notice_no_passport());
		// The muted text colour is about 2:1 on this muted panel.
		expect(html).not.toContain('text-muted-foreground');
	});
});

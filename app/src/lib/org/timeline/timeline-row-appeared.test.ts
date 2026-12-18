import { describe, expect, test } from 'vitest';

import { TimelineRowAppeared } from './timeline-row-appeared.svelte.js';

describe('TimelineRowAppeared', () => {
	test('first notice seeds without flashing', () => {
		const store = new TimelineRowAppeared();
		store.noticeIds(['a', 'b']);
		expect(store.has('a')).toBe(false);
		expect(store.has('b')).toBe(false);
	});

	test('later new ids flash; known ids stay quiet', () => {
		const store = new TimelineRowAppeared();
		store.noticeIds(['a']);
		store.noticeIds(['a', 'b']);
		expect(store.has('a')).toBe(false);
		expect(store.has('b')).toBe(true);

		store.noticeIds(['a', 'b', 'c']);
		expect(store.has('b')).toBe(true);
		expect(store.has('c')).toBe(true);

		store.clear('b');
		expect(store.has('b')).toBe(false);
		expect(store.has('c')).toBe(true);
	});

	test('quiet notice absorbs new ids without activating the appear ring', () => {
		const store = new TimelineRowAppeared();
		store.noticeIds(['a']);
		store.noticeIds(['a', 'b'], { quiet: true });
		expect(store.has('b')).toBe(false);

		store.noticeIds(['a', 'b', 'c']);
		expect(store.has('b')).toBe(false);
		expect(store.has('c')).toBe(true);
	});

	test('reset re-seeds without flash', () => {
		const store = new TimelineRowAppeared();
		store.noticeIds(['a']);
		store.noticeIds(['a', 'b']);
		expect(store.has('b')).toBe(true);

		store.reset();
		expect(store.has('b')).toBe(false);

		store.noticeIds(['a', 'b', 'c']);
		expect(store.has('a')).toBe(false);
		expect(store.has('b')).toBe(false);
		expect(store.has('c')).toBe(false);
	});

	test('empty notice after seed does not clear seen memory', () => {
		const store = new TimelineRowAppeared();
		store.noticeIds(['a']);
		store.noticeIds([]);
		store.noticeIds(['a', 'b']);
		expect(store.has('a')).toBe(false);
		expect(store.has('b')).toBe(true);
	});
});

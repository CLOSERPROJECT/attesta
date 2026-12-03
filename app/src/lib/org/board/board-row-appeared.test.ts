import { describe, expect, test } from 'vitest';

import { BoardRowAppeared } from './board-row-appeared.svelte.js';

describe('BoardRowAppeared', () => {
	test('first notice seeds without flashing', () => {
		const store = new BoardRowAppeared();
		store.noticeIds(['a', 'b']);
		expect(store.has('a')).toBe(false);
		expect(store.has('b')).toBe(false);
	});

	test('later new ids flash; known ids stay quiet', () => {
		const store = new BoardRowAppeared();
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

	test('reset re-seeds without flash', () => {
		const store = new BoardRowAppeared();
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
		const store = new BoardRowAppeared();
		store.noticeIds(['a']);
		store.noticeIds([]);
		store.noticeIds(['a', 'b']);
		expect(store.has('a')).toBe(false);
		expect(store.has('b')).toBe(true);
	});
});

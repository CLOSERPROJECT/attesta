import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { afterEach, describe, expect, test, vi } from 'vitest';

import {
	PREVIEW_READY_SOURCE,
	PREVIEW_READY_TYPE,
	createHostPreviewHandshake,
	isPreviewReadyMessage,
	notifyPaintReady,
	previewReadyMessage
} from './preview-handshake.js';

const here = dirname(fileURLToPath(import.meta.url));
const repoRoot = join(here, '../../..');

afterEach(() => {
	vi.useRealTimers();
});

describe('preview ready message', () => {
	test('builder and guard agree on wire shape', () => {
		const msg = previewReadyMessage();
		expect(msg).toEqual({ type: PREVIEW_READY_TYPE, source: PREVIEW_READY_SOURCE });
		expect(isPreviewReadyMessage(msg)).toBe(true);
		expect(isPreviewReadyMessage(null)).toBe(false);
		expect(isPreviewReadyMessage({ type: PREVIEW_READY_TYPE })).toBe(false);
		expect(isPreviewReadyMessage({ type: 'other', source: PREVIEW_READY_SOURCE })).toBe(false);
	});

	test('notifyPaintReady posts when embedded; no-op when top-level', () => {
		const postMessage = vi.fn();
		const parent = { postMessage } as unknown as Window;
		const selfWin = {
			parent,
			location: { origin: 'https://example.test' }
		} as unknown as Window;

		notifyPaintReady({ self: selfWin, parent: selfWin });
		expect(postMessage).not.toHaveBeenCalled();

		notifyPaintReady({ self: selfWin, parent, origin: 'https://example.test' });
		expect(postMessage).toHaveBeenCalledWith(previewReadyMessage(), 'https://example.test');
	});
});

describe('createHostPreviewHandshake', () => {
	function harness(overrides?: { slowHintMs?: number; readyTimeoutMs?: number }) {
		vi.useFakeTimers();
		const copies: string[] = [];
		const states: string[] = [];
		const hs = createHostPreviewHandshake({
			slowHintMs: overrides?.slowHintMs ?? 8_000,
			readyTimeoutMs: overrides?.readyTimeoutMs ?? 12_000,
			onLoadingCopy: (c) => copies.push(c),
			onState: (s) => states.push(s),
			setTimeout: (fn, ms) => setTimeout(fn, ms),
			clearTimeout: (id) => clearTimeout(id)
		});
		return { hs, copies, states };
	}

	test('loading → ready on valid message', () => {
		const { hs, copies, states } = harness();
		hs.reset();
		expect(hs.revealed).toBe(false);
		expect(states).toEqual(['loading']);
		expect(copies).toEqual(['loading']);

		expect(hs.acceptMessage(previewReadyMessage())).toBe(true);
		expect(hs.revealed).toBe(true);
		expect(states).toEqual(['loading', 'ready']);

		expect(hs.acceptMessage(previewReadyMessage())).toBe(true);
		expect(states).toEqual(['loading', 'ready']);
	});

	test('ignores bad messages', () => {
		const { hs, states } = harness();
		hs.reset();
		expect(hs.acceptMessage({ type: 'nope', source: PREVIEW_READY_SOURCE })).toBe(false);
		expect(hs.acceptMessage(null)).toBe(false);
		expect(hs.revealed).toBe(false);
		expect(states).toEqual(['loading']);
	});

	test('timeout reveal and slow hint', () => {
		const { hs, copies, states } = harness({ slowHintMs: 100, readyTimeoutMs: 200 });
		hs.reset();

		vi.advanceTimersByTime(100);
		expect(copies).toEqual(['loading', 'slow']);
		expect(hs.revealed).toBe(false);

		vi.advanceTimersByTime(100);
		expect(hs.revealed).toBe(true);
		expect(states).toEqual(['loading', 'ready']);
	});

	test('reset clears revealed and re-arms', () => {
		const { hs, states } = harness({ readyTimeoutMs: 50 });
		hs.reset();
		hs.reveal();
		expect(hs.revealed).toBe(true);

		hs.reset();
		expect(hs.revealed).toBe(false);
		expect(states.at(-1)).toBe('loading');

		vi.advanceTimersByTime(50);
		expect(hs.revealed).toBe(true);
	});

	test('dispose clears timers so timeout does not fire', () => {
		const { hs, states } = harness({ readyTimeoutMs: 50 });
		hs.reset();
		hs.dispose();
		vi.advanceTimersByTime(100);
		expect(hs.revealed).toBe(false);
		expect(states).toEqual(['loading']);
	});

	test('onOpened first open arms without reload; themeBooted reopens with reload', () => {
		const { hs } = harness();

		expect(hs.onOpened({ themeBooted: false, hasSrc: true })).toEqual({ reloadSrc: false });
		expect(hs.revealed).toBe(false);

		hs.reveal();
		expect(hs.onOpened({ themeBooted: false, hasSrc: true })).toEqual({ reloadSrc: false });
		expect(hs.revealed).toBe(true);

		expect(hs.onOpened({ themeBooted: true, hasSrc: false })).toEqual({ reloadSrc: false });
		expect(hs.revealed).toBe(true);

		expect(hs.onOpened({ themeBooted: true, hasSrc: true })).toEqual({ reloadSrc: true });
		expect(hs.revealed).toBe(false);
	});

	test('onClosed clears timers', () => {
		const { hs, states } = harness({ readyTimeoutMs: 50 });
		hs.reset();
		hs.onClosed();
		vi.advanceTimersByTime(100);
		expect(hs.revealed).toBe(false);
		expect(states).toEqual(['loading']);
	});
});

describe('host wire contract', () => {
	test('web/src/main.js contains exported TYPE and SOURCE strings', () => {
		const mainJs = readFileSync(join(repoRoot, 'web/src/main.js'), 'utf8');
		expect(mainJs).toContain(PREVIEW_READY_TYPE);
		expect(mainJs).toContain(PREVIEW_READY_SOURCE);
	});
});

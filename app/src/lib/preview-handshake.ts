/** Wire + host state machine for Org stream View preview (iframe guest ↔ dialog host). */

export const PREVIEW_READY_TYPE = 'attesta:org-preview-ready' as const;
export const PREVIEW_READY_SOURCE = 'attesta-org-preview' as const;

export const PREVIEW_SLOW_HINT_MS = 8_000;
export const PREVIEW_READY_TIMEOUT_MS = 12_000;

export type PreviewReadyMessage = {
	type: typeof PREVIEW_READY_TYPE;
	source: typeof PREVIEW_READY_SOURCE;
};

export type PreviewLoadState = 'loading' | 'ready';
export type PreviewLoadingCopy = 'loading' | 'slow';

export function previewReadyMessage(): PreviewReadyMessage {
	return { type: PREVIEW_READY_TYPE, source: PREVIEW_READY_SOURCE };
}

export function isPreviewReadyMessage(data: unknown): data is PreviewReadyMessage {
	if (!data || typeof data !== 'object') return false;
	const msg = data as Record<string, unknown>;
	return msg.type === PREVIEW_READY_TYPE && msg.source === PREVIEW_READY_SOURCE;
}

/**
 * Guest: post paint-ready to the embedding host. No-op when not in an iframe.
 */
export function notifyPaintReady(opts?: {
	self?: Window;
	parent?: Window | null;
	origin?: string;
}): void {
	const selfWin = opts?.self ?? (typeof window !== 'undefined' ? window : undefined);
	if (!selfWin) return;
	const parent = opts?.parent ?? selfWin.parent;
	if (!parent || parent === selfWin) return;
	const origin = opts?.origin ?? selfWin.location.origin;
	parent.postMessage(previewReadyMessage(), origin);
}

export type HostPreviewHandshake = {
	readonly revealed: boolean;
	reset(): void;
	reveal(): void;
	acceptMessage(data: unknown): boolean;
	dispose(): void;
	/** Dialog closed — clear timers only. */
	onClosed(): void;
	/**
	 * Dialog opened. Resets loading when needed.
	 * `reloadSrc: true` means the adapter should reassign iframe.src (themeBooted reopen).
	 */
	onOpened(input: { themeBooted: boolean; hasSrc: boolean }): { reloadSrc: boolean };
};

type TimerHandle = ReturnType<typeof setTimeout>;

export function createHostPreviewHandshake(opts: {
	slowHintMs?: number;
	readyTimeoutMs?: number;
	onLoadingCopy: (copy: PreviewLoadingCopy) => void;
	onState: (state: PreviewLoadState) => void;
	setTimeout?: (fn: () => void, ms: number) => TimerHandle;
	clearTimeout?: (id: TimerHandle) => void;
}): HostPreviewHandshake {
	const slowHintMs = opts.slowHintMs ?? PREVIEW_SLOW_HINT_MS;
	const readyTimeoutMs = opts.readyTimeoutMs ?? PREVIEW_READY_TIMEOUT_MS;
	const schedule = opts.setTimeout ?? ((fn, ms) => globalThis.setTimeout(fn, ms));
	const clear = opts.clearTimeout ?? ((id) => globalThis.clearTimeout(id));

	let revealed = false;
	let slowHintTimeout: TimerHandle | 0 = 0;
	let readyTimeout: TimerHandle | 0 = 0;

	const clearLoadTimers = () => {
		if (slowHintTimeout) {
			clear(slowHintTimeout);
			slowHintTimeout = 0;
		}
		if (readyTimeout) {
			clear(readyTimeout);
			readyTimeout = 0;
		}
	};

	const reveal = () => {
		if (revealed) return;
		revealed = true;
		clearLoadTimers();
		opts.onState('ready');
	};

	const armLoadTimers = () => {
		clearLoadTimers();
		slowHintTimeout = schedule(() => {
			if (!revealed) opts.onLoadingCopy('slow');
		}, slowHintMs);
		// Reveal anyway so a hung guest never leaves the dialog blank forever.
		readyTimeout = schedule(reveal, readyTimeoutMs);
	};

	const reset = () => {
		revealed = false;
		opts.onState('loading');
		opts.onLoadingCopy('loading');
		armLoadTimers();
	};

	return {
		get revealed() {
			return revealed;
		},
		reset,
		reveal,
		acceptMessage(data) {
			if (!isPreviewReadyMessage(data)) return false;
			reveal();
			return true;
		},
		dispose: clearLoadTimers,
		onClosed: clearLoadTimers,
		onOpened({ themeBooted, hasSrc }) {
			if (!themeBooted) {
				if (!revealed) reset();
				return { reloadSrc: false };
			}
			if (!hasSrc) return { reloadSrc: false };
			reset();
			return { reloadSrc: true };
		}
	};
}

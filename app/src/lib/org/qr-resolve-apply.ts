import { resolveDraftAddress } from './drafts.js';
import {
	qrResolveFailedMessage,
	type QrNavigate,
	type QrResolveResult
} from './qr-resolve-port.js';
import type { PostCommitTarget } from './worklist-nav.js';

/** A scanned provisional Task for the timeline to open; `seed` picks its row. */
export type ScanFocus = {
	stream: string;
	instance: string;
	jobId: string;
	taskId: string;
	seed: Record<string, string>;
};

export type QrApplyNavigate = {
	kind: 'navigate';
	target: PostCommitTarget;
	taskPath: string;
	draftInstanceKey: string;
	seed: Record<string, unknown>;
	/** Set when the Task has no Job instance yet. */
	focus?: ScanFocus;
};

export type QrApplyOutcome = QrApplyNavigate | { kind: 'error'; message: string };

function seedAsStrings(seed: Record<string, unknown> | undefined): Record<string, string> {
	if (!seed) return {};
	const out: Record<string, string> = {};
	for (const [k, v] of Object.entries(seed)) {
		if (!k || v == null) continue;
		out[k] = typeof v === 'string' ? v : String(v);
	}
	return out;
}

export function qrNavigateTarget(nav: QrNavigate, stream: string): PostCommitTarget {
	const instance = (nav.streamInstanceId ?? '').trim();
	return {
		kind: 'task',
		stream,
		instance,
		jobId: nav.jobId,
		jobInstanceId: nav.jobInstanceId,
		taskId: nav.taskId
	};
}

export function interpretQrResolve(result: QrResolveResult, stream: string): QrApplyOutcome {
	if (result.error?.message) {
		return { kind: 'error', message: result.error.message };
	}
	const nav = result.navigate;
	if (!nav) {
		return { kind: 'error', message: qrResolveFailedMessage() };
	}
	const strings = seedAsStrings(result.seed ?? undefined);
	const row = nav.seedField ? strings[nav.seedField] : undefined;
	// The Draft bag must be the one the row's `?seed.*` link opens.
	const rowSeed = nav.seedField && row ? { [nav.seedField]: row } : strings;
	const draft = resolveDraftAddress({ task: nav, hrefSeed: rowSeed, openSeed: null });
	const target = qrNavigateTarget(nav, stream);
	return {
		kind: 'navigate',
		target,
		taskPath: draft.taskPath,
		draftInstanceKey: draft.draftBagInstanceKey,
		seed: result.seed ?? {},
		...(nav.jobInstanceId === ''
			? {
					focus: {
						stream,
						instance: (nav.streamInstanceId ?? '').trim(),
						jobId: nav.jobId,
						taskId: nav.taskId,
						seed: rowSeed
					}
				}
			: {})
	};
}

/** Cold `/app/{stream}?entityId=` — capture raw then strip query so resolve runs once. */
export function takeColdEntityIdRaw(href: string): {
	raw: string | null;
	strippedHref: string;
} {
	let url: URL;
	try {
		url = new URL(href);
	} catch {
		return { raw: null, strippedHref: href };
	}
	const entityId = url.searchParams.get('entityId');
	if (entityId == null || entityId.trim() === '') {
		return { raw: null, strippedHref: href };
	}
	const raw = href;
	url.searchParams.delete('entityId');
	const qs = url.searchParams.toString();
	const strippedHref = `${url.pathname}${qs ? `?${qs}` : ''}${url.hash}`;
	return { raw, strippedHref };
}

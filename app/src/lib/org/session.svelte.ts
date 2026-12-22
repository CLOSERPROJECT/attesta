import { SvelteMap } from 'svelte/reactivity';

import {
	type CommitDomainPort,
	type CommitOutcome,
	type CommitRequest,
	type HttpLinkItem,
	CommitDomainError
} from './commit-port.js';
import { failedEffectsNotice } from './failed-effects.js';
import { isPageOutOfDate } from './refusal-text.js';
import { orgToast } from './toast.svelte.js';
import { createHttpCommitDomainPort } from './http-commit-port.js';
import {
	draftKey,
	resolveDraftAddress,
	type DraftEntry,
	type ResolvedDraftAddress
} from './drafts.js';
import type { ScanFocus } from './qr-resolve-apply.js';
import {
	browserStorage,
	orgDraftStorageKey,
	loadDirtyDraftsForIdentity,
	removeStoredDraft,
	writeStoredDraft,
	type StorageLike
} from './draft-storage.js';
import { createHttpLoadDomainPort } from './http-load-port.js';
import type { LoadDomainPort } from './load-port.js';
import { operatorFromLoad, type OperatorIdentity } from './form/operator-identity.js';
import { FormUploads, type FormUploadsDeps } from './form/form-uploads.svelte.js';
import type { TaskAddress } from './task-address.js';
import { orderedJobIdsFromWorklist, taskPath, type LoadResult, type WorklistJob } from './types.js';

/** Debounce for dirty Draft localStorage writes. */
export const DEFAULT_DRAFT_DEBOUNCE_MS = 300;

export type DraftPersistClock = {
	setTimeout: (fn: () => void, ms: number) => unknown;
	clearTimeout: (id: unknown) => void;
};

const defaultClock: DraftPersistClock = {
	setTimeout: (fn, ms) => globalThis.setTimeout(fn, ms),
	clearTimeout: (id) => globalThis.clearTimeout(id as ReturnType<typeof setTimeout>)
};

export type OrgSessionOptions = {
	load?: LoadDomainPort;
	commit?: CommitDomainPort;
	/** When false, skip background hydrate (tests inject result). Default true. */
	hydrate?: boolean;
	/** Injected storage (browser localStorage + memory fake). Default browser. */
	storage?: StorageLike | null;
	debounceMs?: number;
	clock?: DraftPersistClock;
	/** When false, skip beforeunload / pagehide flush listeners. Default true in browser. */
	flushOnHide?: boolean;
};

type DraftIdentity = { org: string; stream: string; userId: string };

/** Hears each Commit's lifecycle; OrgSession runs one Commit at a time. */
export type CommitObserver = {
	started(): void;
	/** Revision the Commit wrote, or null when it failed or the server sent none. */
	settled(revision: number | null): void;
	/** The refusal showed that the page is no longer true, whatever the revision says. */
	outOfDate?(): void;
};

export class OrgSession {
	readonly load: LoadDomainPort;
	readonly commitPort: CommitDomainPort;
	readonly #storage: StorageLike | null;
	readonly #debounceMs: number;
	readonly #clock: DraftPersistClock;
	readonly #pendingTimers = new SvelteMap<string, unknown>();
	// Plain Set: observers only gate Commit notifications, never render.
	// eslint-disable-next-line svelte/prefer-svelte-reactivity
	readonly #commitObservers = new Set<CommitObserver>();
	// Plain Map: read once when a form opens, never rendered.
	// eslint-disable-next-line svelte/prefer-svelte-reactivity
	readonly #uploads = new Map<string, FormUploads>();
	#identity: DraftIdentity | null = null;
	#hideCleanup: (() => void) | null = null;

	result = $state.raw<LoadResult | null>(null);
	loading = $state(false);
	committing = $state(false);
	error = $state.raw<string | null>(null);
	commitError = $state.raw<string | null>(null);
	/** Set with `commitError` when there is a code to word it by. */
	commitRefusal = $state.raw<CommitDomainError | null>(null);
	#commitForm = '';
	#page = '';
	/** Last Commit HttpPort links (FormPlan strip can wait for ticket 14). */
	lastHttpLinks = $state.raw<HttpLinkItem[]>([]);
	drafts = $state.raw<Record<string, DraftEntry>>({});
	/**
	 * Seed captured for a Task path after URL strip (timeline soft-nav loses `?seed.*`).
	 * Timeline embeds with an href seed prop do not need this; deep-links do.
	 */
	openSeeds = $state.raw<Record<string, Record<string, string>>>({});
	/** Waits for the timeline of its stream instance: `?task=` cannot name a seeded row. */
	scanFocus = $state.raw<ScanFocus | null>(null);

	constructor(options: OrgSessionOptions = {}) {
		this.load = options.load ?? createHttpLoadDomainPort();
		this.commitPort = options.commit ?? createHttpCommitDomainPort();
		this.#storage = options.storage !== undefined ? options.storage : browserStorage();
		this.#debounceMs = options.debounceMs ?? DEFAULT_DRAFT_DEBOUNCE_MS;
		this.#clock = options.clock ?? defaultClock;
		if (options.hydrate !== false) {
			void this.hydrate();
		}
		const attachHide =
			options.flushOnHide !== false && typeof window !== 'undefined' && this.#storage != null;
		if (attachHide) {
			const onHide = () => this.flushPendingDrafts();
			const onVis = () => {
				if (document.visibilityState === 'hidden') onHide();
			};
			window.addEventListener('beforeunload', onHide);
			window.addEventListener('pagehide', onHide);
			document.addEventListener('visibilitychange', onVis);
			this.#hideCleanup = () => {
				window.removeEventListener('beforeunload', onHide);
				window.removeEventListener('pagehide', onHide);
				document.removeEventListener('visibilitychange', onVis);
			};
		}
	}

	/** Test / teardown: drop hide listeners. */
	dispose = (): void => {
		this.#hideCleanup?.();
		this.#hideCleanup = null;
		this.#cancelAllPending();
	};

	observeCommits = (observer: CommitObserver): (() => void) => {
		this.#commitObservers.add(observer);
		return () => {
			this.#commitObservers.delete(observer);
		};
	};

	jobIds = $derived(orderedJobIdsFromWorklist(this.result?.worklist));

	/** Chrome `$operator` from Load projection (session Gate → LoadResult). */
	operator = (): OperatorIdentity | undefined => operatorFromLoad(this.result);

	worklistJob = (jobId: string): WorklistJob | null => {
		const jobs = this.result?.worklist.jobs;
		if (!jobs?.length) return null;
		return jobs.find((row) => row.jobId === jobId) ?? null;
	};

	getDraft = (taskPath: string, jobInstanceId: string): Record<string, unknown> | null => {
		return this.drafts[draftKey(taskPath, jobInstanceId)]?.value ?? null;
	};

	/** Dirty operator/QR write — counts for marks/persist until clearDraft. */
	setDraft = (taskPath: string, jobInstanceId: string, value: Record<string, unknown>): void => {
		const key = draftKey(taskPath, jobInstanceId);
		const prior = this.drafts[key];
		this.drafts = {
			...this.drafts,
			[key]: {
				value,
				dirty: true,
				...(prior?.seededFields !== undefined ? { seededFields: prior.seededFields } : {})
			}
		};
		this.#schedulePersist(key, value);
	};

	/**
	 * Non-dirty seed write. Does not count for marks/persist.
	 * If the key is already dirty, dirty sticks (no undirty-by-seed).
	 * Optional seededFields records URL/QR provenance for operator lock.
	 */
	seedDraft = (
		taskPath: string,
		jobInstanceId: string,
		value: Record<string, unknown>,
		seededFields?: readonly string[]
	): void => {
		const key = draftKey(taskPath, jobInstanceId);
		const prior = this.drafts[key];
		const fields = seededFields !== undefined ? seededFields : prior?.seededFields;
		this.drafts = {
			...this.drafts,
			[key]: {
				value,
				dirty: prior?.dirty ?? false,
				...(fields !== undefined ? { seededFields: fields } : {})
			}
		};
	};

	getDraftEntry = (taskPath: string, draftBagInstanceKey: string): DraftEntry | null => {
		return this.drafts[draftKey(taskPath, draftBagInstanceKey)] ?? null;
	};

	rememberOpenSeed = (taskPath: string, seed: Record<string, string>): void => {
		if (Object.keys(seed).length === 0) {
			this.clearOpenSeed(taskPath);
			return;
		}
		this.openSeeds = {
			...this.openSeeds,
			[taskPath]: { ...seed }
		};
	};

	getOpenSeed = (taskPath: string): Record<string, string> | null => {
		const seed = this.openSeeds[taskPath];
		return seed ? { ...seed } : null;
	};

	requestScanFocus = (focus: ScanFocus): void => {
		this.scanFocus = focus;
	};

	draftAddress = (
		task: Pick<TaskAddress, 'jobId' | 'taskId' | 'jobInstanceId'>,
		hrefSeed?: Record<string, string>
	): ResolvedDraftAddress => {
		return resolveDraftAddress({
			task,
			hrefSeed,
			openSeed: this.openSeeds[taskPath(task.jobId, task.taskId)] ?? null
		});
	};

	clearOpenSeed = (taskPath: string): void => {
		if (!(taskPath in this.openSeeds)) return;
		const next = { ...this.openSeeds };
		delete next[taskPath];
		this.openSeeds = next;
	};

	hasDirtyDraft = (taskPath: string, draftBagInstanceKey: string): boolean => {
		return this.drafts[draftKey(taskPath, draftBagInstanceKey)]?.dirty === true;
	};

	/**
	 * The uploads of a Draft, for a form that opens on it. Those that closing the form cuts short
	 * wait with the Draft; without a dirty Draft the person has discarded or sent the form.
	 */
	openUploads = (
		taskPath: string,
		draftBagInstanceKey: string,
		deps: FormUploadsDeps
	): { uploads: FormUploads; close: () => void } => {
		const key = draftKey(taskPath, draftBagInstanceKey);
		const uploads = this.#uploads.get(key) ?? new FormUploads();
		this.#uploads.set(key, uploads);
		uploads.join(deps);
		const close = () =>
			uploads.leave(() => {
				if (!uploads.empty && this.hasDirtyDraft(taskPath, draftBagInstanceKey)) return;
				if (this.#uploads.get(key) === uploads) this.#uploads.delete(key);
			});
		return { uploads, close };
	};

	clearDraft = (taskPath: string, jobInstanceId: string): void => {
		const key = draftKey(taskPath, jobInstanceId);
		this.#uploads.get(key)?.discard();
		this.#cancelPersist(key);
		if (key in this.drafts) {
			const next = { ...this.drafts };
			delete next[key];
			this.drafts = next;
		}
		const id = this.#identity;
		if (id) {
			removeStoredDraft(this.#storage, orgDraftStorageKey(id.org, id.stream, id.userId, key));
		}
	};

	/** Drop a prefill-only (non-dirty) draft so the next mount reseeds from a fresher bundle. Dirty drafts stay. */
	dropSeededDraft = (taskPath: string, draftBagInstanceKey: string): void => {
		const key = draftKey(taskPath, draftBagInstanceKey);
		const entry = this.drafts[key];
		if (!entry || entry.dirty) return;
		const next = { ...this.drafts };
		delete next[key];
		this.drafts = next;
	};

	/** Force pending debounced writes to storage (page hide / tests). */
	flushPendingDrafts = (): void => {
		const pending = [...this.#pendingTimers.keys()];
		for (const key of pending) {
			this.#cancelPersist(key);
			const entry = this.drafts[key];
			if (entry?.dirty) {
				this.#persistNow(key, entry.value);
			}
		}
	};

	/** Current stream/instance for Load and draft persistence. */
	#scope: { stream: string; instance: string } | null = null;

	setScope = (scope: { stream: string; instance: string }): void => {
		this.#scope = {
			stream: scope.stream.trim(),
			instance: scope.instance.trim()
		};
	};

	hydrate = async (
		scope?: { stream: string; instance: string },
		opts?: { keepOnError?: boolean }
	): Promise<void> => {
		if (scope) this.setScope(scope);
		const active = this.#scope;
		if (!active?.stream || !active.instance) {
			this.error = 'stream and instance required';
			return;
		}
		this.loading = true;
		this.error = null;
		try {
			this.result = await this.load.load(active);
			this.#syncIdentityFromResult(this.result, active.stream);
		} catch (err) {
			if (!opts?.keepOnError) {
				this.result = null;
			}
			this.error = err instanceof Error ? err.message : String(err);
		} finally {
			this.loading = false;
		}
	};

	/**
	 * Re-Load Worklist without wiping client Drafts.
	 * Used after Commit denial so chrome matches server truth.
	 * Does not rehydrate from storage (in-memory dirty wins).
	 */
	refreshKeepDrafts = async (): Promise<void> => {
		const active = this.#scope;
		if (!active?.stream || !active.instance) {
			this.error = 'stream and instance required';
			return;
		}
		this.loading = true;
		try {
			this.result = await this.load.load(active);
			this.error = null;
			// Identity change still resets bag; same-identity refresh does not rehydrate.
			this.#syncIdentityFromResult(this.result, active.stream, {
				rehydrateOnlyOnChange: true
			});
		} catch (err) {
			// Keep prior result; surface Load failure separately from Commit denial.
			this.error = err instanceof Error ? err.message : String(err);
		} finally {
			this.loading = false;
		}
	};

	/**
	 * Commit sealed value. On success: replace Worklist from response, clear Draft
	 * keyed by the request id (provisional '' → `_new`), return outcome for
	 * post-Commit routing. On failure: keep Draft, re-Load, surface error.
	 */
	commit = async (req: CommitRequest): Promise<CommitOutcome | null> => {
		if (this.committing) return null;
		this.committing = true;
		this.commitError = null;
		this.commitRefusal = null;
		this.#commitForm = draftKey(req.taskPath, req.draftBagInstanceKey ?? req.jobInstanceId);
		const page = this.#page;
		let settledRevision: number | null = null;
		for (const observer of this.#commitObservers) observer.started();
		try {
			const { draftBagInstanceKey: bagKey, ...wire } = req;
			const committed = await this.commitPort.commit(wire);
			settledRevision = committed.revision ?? null;
			const prior = this.result;
			if (prior) {
				this.result = {
					...prior,
					org: committed.org || prior.org,
					worklist: committed.worklist
				};
			} else {
				await this.refreshKeepDrafts();
				const loaded = this.result;
				if (loaded) {
					this.result = {
						...loaded,
						worklist: committed.worklist
					};
				}
			}
			this.lastHttpLinks = committed.links ?? [];
			const notice = failedEffectsNotice(committed.failedEffects);
			// Longer than other toasts: the page may move on while it is being read.
			if (notice) orgToast.show(notice, 15_000);
			this.clearDraft(req.taskPath, bagKey ?? req.jobInstanceId);
			this.clearOpenSeed(req.taskPath);
			return {
				jobInstanceId: committed.jobInstanceId,
				...(committed.submissionId !== undefined ? { submissionId: committed.submissionId } : {}),
				worklist: committed.worklist,
				navigation: committed.navigation,
				continueNavigation: committed.continueNavigation ?? null,
				nextTaskFormBundle: committed.nextTaskFormBundle ?? null,
				...(committed.revision !== undefined ? { revision: committed.revision } : {})
			};
		} catch (err) {
			const refusal = err instanceof CommitDomainError ? err : null;
			if (page === this.#page) {
				this.commitError = err instanceof Error ? err.message : String(err);
				this.commitRefusal = refusal;
			}
			if (refusal && isPageOutOfDate(refusal.code, refusal.details)) {
				for (const observer of this.#commitObservers) observer.outOfDate?.();
			}
			this.lastHttpLinks = [];
			await this.refreshKeepDrafts();
			return null;
		} finally {
			this.committing = false;
			for (const observer of this.#commitObservers) observer.settled(settledRevision);
		}
	};

	/** A refusal belongs to the page it was made on: showing another one drops it. */
	showPage = (page: string): void => {
		if (page === this.#page) return;
		this.#page = page;
		this.commitError = null;
		this.commitRefusal = null;
	};

	/** A refusal is about one form: it goes only when that form is no longer what was refused. */
	clearCommitRefusal = (taskPath: string, jobInstanceId: string): void => {
		if (this.#commitForm !== draftKey(taskPath, jobInstanceId)) return;
		this.commitError = null;
		this.commitRefusal = null;
	};

	/** Clear session leave-link state (stay → recap, or non-stay post-Commit navigate). */
	clearLinksStay = (): void => {
		this.lastHttpLinks = [];
	};

	#syncIdentityFromResult = (
		result: LoadResult | null,
		stream: string,
		opts: { rehydrateOnlyOnChange?: boolean } = {}
	): void => {
		if (!result?.org || !result.userId || !stream) return;
		const next: DraftIdentity = {
			org: result.org,
			stream,
			userId: result.userId
		};
		const prev = this.#identity;
		const changed =
			prev == null ||
			prev.org !== next.org ||
			prev.stream !== next.stream ||
			prev.userId !== next.userId;
		if (!changed) {
			// Same identity: never rebuild bag from storage on refreshKeepDrafts.
			if (opts.rehydrateOnlyOnChange) return;
			return;
		}
		if (prev) {
			this.flushPendingDrafts();
			this.drafts = {};
			for (const uploads of this.#uploads.values()) uploads.discard();
			this.#uploads.clear();
			this.#cancelAllPending();
		}
		this.#identity = next;
		this.#rehydrateFromStorage(next, { keepMemoryDirty: prev == null });
		if (prev == null) {
			// Dirty writes that landed before identity can now persist.
			for (const [key, entry] of Object.entries(this.drafts)) {
				if (entry.dirty) this.#schedulePersist(key, entry.value);
			}
		}
	};

	#rehydrateFromStorage = (id: DraftIdentity, opts: { keepMemoryDirty: boolean }): void => {
		const loaded = loadDirtyDraftsForIdentity(this.#storage, id.org, id.stream, id.userId);
		const next: Record<string, DraftEntry> = opts.keepMemoryDirty ? { ...this.drafts } : {};
		for (const [key, value] of Object.entries(loaded)) {
			const prior = next[key];
			if (prior?.dirty) continue; // in-memory dirty wins
			next[key] = { value, dirty: true };
		}
		this.drafts = next;
	};

	#schedulePersist = (key: string, value: Record<string, unknown>): void => {
		if (!this.#identity || !this.#storage) return;
		this.#cancelPersist(key);
		if (this.#debounceMs <= 0) {
			this.#persistNow(key, value);
			return;
		}
		this.#pendingTimers.set(
			key,
			this.#clock.setTimeout(() => {
				this.#pendingTimers.delete(key);
				this.#persistNow(key, value);
			}, this.#debounceMs)
		);
	};

	#persistNow = (key: string, value: Record<string, unknown>): void => {
		const id = this.#identity;
		if (!id || !this.#storage) return;
		writeStoredDraft(this.#storage, orgDraftStorageKey(id.org, id.stream, id.userId, key), value);
	};

	#cancelPersist = (key: string): void => {
		const timer = this.#pendingTimers.get(key);
		if (timer == null) return;
		this.#clock.clearTimeout(timer);
		this.#pendingTimers.delete(key);
	};

	#cancelAllPending = (): void => {
		for (const key of [...this.#pendingTimers.keys()]) {
			this.#cancelPersist(key);
		}
	};
}

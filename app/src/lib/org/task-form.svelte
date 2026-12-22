<script lang="ts">
	import { onDestroy, untrack, type Snippet } from 'svelte';

	import * as m from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';

	import type { CommitOutcome } from './commit-port.js';
	import { orgSession } from './org-app.svelte.js';
	import { needsStartingNewMint, normalizeJobInstanceId } from './task-address.js';
	import { taskPath } from './types.js';
	import ConfigForm from './form/config-form.svelte';
	import { ActingRoleChoice } from './form/acting-role.svelte.js';
	import { emptySnapshot } from './form/domain-snapshot.js';
	import {
		catalogsFromBundleBindings,
		chromeDisplayFromBundleBindings,
		domainFromBundleBindings,
		numberingFromBundle,
		planFromTaskFormBundle,
		todayFromBundleBindings,
		type TaskFormBundle
	} from './form/task-form-bundle.js';
	import { LiveTaskForm } from './form/live-task-form.svelte.js';
	import { serverErrors } from './form/server-errors.js';
	import { openTaskForm } from './form/task-form-opening.js';
	import {
		forChrome,
		holdLiveNumbering,
		settleLiveNumberingPeek,
		transitionLiveNumbering,
		unboundLiveNumbering,
		type LiveNumberingState
	} from './form/live-numbering.js';
	import { createHttpTaskFormPort } from './http-task-form-port.js';
	import type { TaskFormPort } from './task-form-port.js';
	import { submitErrorLines, type SubmitValidationError } from './form/submit-validation.js';
	import { scrollFormIntoView } from './timeline/scroll-form-into-view.js';
	import { setTaskFormSubmitContext } from './form/task-form-submit-context.js';
	import { setPassportInputContext } from './form/passport-input-context.js';
	import { setFormUploadsContext } from './form/form-uploads-context.js';
	import { createHttpFileUploadPort } from './http-file-upload-port.js';
	import type { FileUploadPort } from './file-upload-port.js';
	import { createHttpInputCandidatesPort } from './http-input-candidates-port.js';
	import type { InputCandidatesPort } from './input-candidates-port.js';

	type Props = {
		stream: string;
		/** Stream instance; omit / empty for Play. */
		instance?: string;
		jobId: string;
		taskId: string;
		/** Empty string = provisional start (first Task / mint). */
		jobInstanceId: string;
		bundle: TaskFormBundle;
		disabled?: boolean;
		/** Preview / locked chrome: omit Commit (do not leave a disabled submit). */
		omitSubmit?: boolean;
		/** Provisional Start (mint.startingNew); also mint when instance is blank. */
		provisionalJob?: boolean;
		/**
		 * `?seed.*` from timeline href (or deep-link). Empty/omitted → unseeded;
		 * after URL strip, session open-seed memory still applies for provisional.
		 */
		seed?: Record<string, string>;
		/** Active scope tab key; written to `bundle.scope.field` in the draft (the field renders hidden). */
		scopeKey?: string;
		/**
		 * Advances after a stay-submit soft remount; reopens the form in place
		 * (no `{#key}` — avoids an empty paint).
		 */
		draftGeneration?: number;
		/** Optional chrome left of the sjsf submit button (same row). */
		submitStart?: Snippet;
		onCommitted?: (outcome: CommitOutcome) => void;
		/** `$next` peek port; tests inject a fake. */
		taskFormPort?: TaskFormPort;
		/** Passport input picker port; tests inject a fake. */
		inputCandidatesPort?: InputCandidatesPort;
		/** File field upload port; tests inject a fake. */
		fileUploadPort?: FileUploadPort;
	};

	let {
		stream,
		instance = '',
		jobId,
		taskId,
		jobInstanceId,
		bundle,
		disabled = false,
		omitSubmit = false,
		provisionalJob = false,
		seed = {},
		scopeKey = '',
		draftGeneration = 0,
		submitStart,
		onCommitted,
		taskFormPort = createHttpTaskFormPort(),
		inputCandidatesPort = createHttpInputCandidatesPort(),
		fileUploadPort = createHttpFileUploadPort()
	}: Props = $props();

	/** Not `orgSession.committing`: another form of the page may be the one that was sent. */
	let submitting = $state(false);

	const acting = new ActingRoleChoice(() => bundle.actingRoles);
	let section = $state<HTMLElement>();

	setTaskFormSubmitContext({
		get omitSubmit() {
			return omitSubmit;
		},
		get submitting() {
			return submitting;
		},
		acting
	});

	setPassportInputContext({
		get stream() {
			return stream;
		},
		get port() {
			return inputCandidatesPort;
		}
	});

	const path = $derived(taskPath(jobId, taskId));
	const draftAddr = $derived(orgSession.draftAddress({ jobId, taskId, jobInstanceId }, seed));
	const draftInstanceKey = $derived(draftAddr.draftBagInstanceKey);
	const drafts = $derived(orgSession.drafts);

	const { uploads, close: closeUploads } = untrack(() =>
		orgSession.openUploads(path, draftInstanceKey, {
			port: () => fileUploadPort,
			target: () => ({
				stream,
				instance,
				jobId,
				taskId,
				jobInstanceId: normalizeJobInstanceId(jobInstanceId)
			}),
			// A form with an upload on its way is one the person has filled in: hold it.
			onStart: () => writeDraft(readDraft())
		})
	);
	setFormUploadsContext(uploads);

	let submitErrors = $state.raw<readonly string[]>([]);
	let submitPresses = $state(0);
	let submittedTooEarly = $state(false);
	const submitHold = $derived(submittedTooEarly ? uploads.submitHold : null);
	$effect(() => {
		if (uploads.submitHold === null) submittedTooEarly = false;
	});
	let live: LiveTaskForm | null = $state(null);
	/** Locks fixed at mount, matching the value the live form read then. */
	let seededFields = $state.raw<readonly string[]>([]);
	// Starts at the mount prop so the first run does not look like an advance.
	let openedDraftGeneration = untrack(() => draftGeneration);
	/** Live `$next` peeks — typed states; never encode unbound as `undefined`/`{}` + baseline. */
	let liveNumbering = $state<LiveNumberingState>(unboundLiveNumbering());
	let numberingPeekGen = 0;

	function readDraft(): Record<string, unknown> {
		void drafts;
		return orgSession.getDraft(path, draftInstanceKey) ?? {};
	}

	function currentNumbering(): Record<string, number> | undefined {
		return forChrome(liveNumbering);
	}

	function writeDraft(next: Record<string, unknown>) {
		orgSession.setDraft(path, draftInstanceKey, next);
	}

	function seedDraftValue(next: Record<string, unknown>) {
		orgSession.seedDraft(path, draftInstanceKey, next);
	}

	/** Live Chrome/Derived `$domain` — bindings bag only. */
	function liveDomain(): unknown {
		return domainFromBundleBindings(bundle.bindings) ?? emptySnapshot();
	}

	function liveCatalogs(): unknown {
		return catalogsFromBundleBindings(bundle.bindings) ?? {};
	}

	function bundleInstance(): { id: string; label?: string } | undefined {
		const raw = bundle.bindings?.instance;
		if (!raw || typeof raw !== 'object' || Array.isArray(raw)) {
			return jobInstanceId ? { id: jobInstanceId } : undefined;
		}
		const rec = raw as Record<string, unknown>;
		const id = typeof rec.id === 'string' ? rec.id : jobInstanceId;
		if (!id) return undefined;
		const out: { id: string; label?: string } = { id };
		if (typeof rec.label === 'string' && rec.label.length > 0) out.label = rec.label;
		return out;
	}

	function onSubmitErrors(errors: readonly SubmitValidationError[]) {
		submitErrors = live ? submitErrorLines(errors, live.plan.schemas) : [];
	}

	async function submitSealed(value: Record<string, unknown>) {
		if (orgSession.committing) return;
		// The press already said so: only move to the question.
		if (acting.unanswered) {
			section?.querySelector<HTMLInputElement>('[data-acting-role]')?.focus();
			return;
		}
		const mint = needsStartingNewMint({ provisionalJob, instance })
			? ({ kind: 'startingNew' } as const)
			: ({ kind: 'none' } as const);
		submitting = true;
		const outcome = await orgSession
			.commit({
				stream,
				instance: instance || undefined,
				taskPath: path,
				jobInstanceId: normalizeJobInstanceId(jobInstanceId),
				value,
				role: acting.role,
				mint,
				draftBagInstanceKey: draftInstanceKey
			})
			.finally(() => (submitting = false));
		if (outcome == null) {
			showRefused(value);
			return;
		}
		onCommitted?.(outcome);
	}

	function showRefused(sent: Record<string, unknown>) {
		const refused = orgSession.commitRefusal;
		if (!refused) return;
		const errors = serverErrors(refused.code, refused.details, sent, getLocale());
		if (errors.length > 0) live?.showRefused(errors);
	}

	function ensureLive(compiled: ReturnType<typeof planFromTaskFormBundle>) {
		if (live === null) {
			live = new LiveTaskForm(compiled, {
				getValue: () => readDraft(),
				setValue: (next) => writeDraft(next),
				seedValue: (next) => seedDraftValue(next),
				getDomain: () => liveDomain(),
				getCatalogs: () => liveCatalogs(),
				getChromeDisplayBag: () => chromeDisplayFromBundleBindings(bundle.bindings),
				getInstance: () => bundleInstance(),
				getToday: () => todayFromBundleBindings(bundle.bindings),
				getNumbering: () => currentNumbering(),
				getOperator: () => orgSession.operator(),
				onSubmit: (value) => {
					void submitSealed(value);
				},
				onSubmitErrors
			});
			return;
		}
		live.updatePlan(compiled);
	}

	function disposeLive() {
		live?.dispose();
		live = null;
	}

	$effect(() => {
		const address = draftAddr;
		const activeScope = scopeKey;
		const next = bundle;
		const generation = draftGeneration;
		// Do not track `drafts` (or `live`): the opening write and the live form's own
		// writes would re-enter this effect (effect_update_depth_exceeded). The panel
		// {#key} remounts TaskForm when the opening changes; a draftGeneration
		// advance reopens it here over the cleared Draft.
		untrack(() => {
			if (generation !== openedDraftGeneration) {
				openedDraftGeneration = generation;
				disposeLive();
				uploads.discard();
				liveNumbering = unboundLiveNumbering();
			}
			if (live !== null) {
				const plan = planFromTaskFormBundle(next, { seededFields });
				if (live.plan.projectionKey !== plan.projectionKey) ensureLive(plan);
				return;
			}
			const opening = openTaskForm({
				bundle: next,
				address,
				scopeKey: activeScope,
				prior: orgSession.getDraftEntry(address.taskPath, address.draftBagInstanceKey)
			});
			if (opening.write) {
				orgSession.seedDraft(
					address.taskPath,
					address.draftBagInstanceKey,
					opening.write.value,
					opening.write.seededFields
				);
			}
			seededFields = opening.seededFields;
			ensureLive(opening.plan);
		});
	});

	// Draft-aware `$next` re-peek (ADR-0021: server peek, no reserve).
	$effect(() => {
		const baseline = numberingFromBundle(bundle);
		void drafts;
		void path;
		void draftInstanceKey;
		void stream;
		void instance;
		void jobId;
		void taskId;
		void jobInstanceId;

		const draft = orgSession.getDraft(path, draftInstanceKey) ?? {};
		const initial = bundle.initialData ?? {};
		// untrack: settled peeked must not re-enter as pending and re-peek forever.
		const previous = untrack(() => liveNumbering);
		if (omitSubmit) {
			// A peek already in flight must not overwrite the held number.
			numberingPeekGen++;
			liveNumbering = holdLiveNumbering(baseline, previous);
			return;
		}
		const { state, shouldPeek } = transitionLiveNumbering(baseline, draft, initial, previous);
		liveNumbering = state;
		if (!shouldPeek) return;

		const gen = ++numberingPeekGen;
		const timer = setTimeout(() => {
			void taskFormPort
				.peekNumbering(
					{
						stream,
						instance: instance || undefined,
						jobId,
						taskId,
						jobInstanceId
					},
					draft
				)
				.then((next) => {
					if (gen !== numberingPeekGen) return;
					liveNumbering = settleLiveNumberingPeek(next);
				})
				.catch(() => {
					if (gen !== numberingPeekGen) return;
					liveNumbering = settleLiveNumberingPeek(undefined);
				});
		}, 300);
		return () => {
			clearTimeout(timer);
		};
	});

	/** Runs before the form library sees the event, so Enter in a field waits too. */
	function holdSubmitForUploads(event: SubmitEvent) {
		submitPresses += 1;
		submittedTooEarly = uploads.submitHold !== null;
		// Said at once, so it shows beside whatever the fields themselves refuse.
		acting.flagUnanswered();
		if (!submittedTooEarly) return;
		event.preventDefault();
		event.stopPropagation();
	}

	function warnBeforeUnload(event: BeforeUnloadEvent) {
		if (uploads.running) event.preventDefault();
	}

	onDestroy(() => {
		closeUploads();
		disposeLive();
	});
</script>

<svelte:window onbeforeunload={warnBeforeUnload} />

<section
	bind:this={section}
	class="space-y-3"
	onsubmitcapture={holdSubmitForUploads}
	data-testid={`task-${taskId}`}
	data-task-path={path}
	data-instance-id={jobInstanceId || 'provisional'}
	data-from-bundle="1"
	data-seeded-fields={seededFields.length ? seededFields.join(',') : undefined}
>
	{#if live?.form}
		<fieldset disabled={disabled || orgSession.committing} class="space-y-3">
			<div class={submitStart ? 'relative' : undefined}>
				<!-- sjsf binds its form context once at mount: a reopened live form needs a fresh ConfigForm. -->
				{#key live}
					<ConfigForm
						form={live.form}
						class={[
							'flex flex-col gap-3 [&_button[type=submit]]:mt-4',
							submitStart ? '[&_button[type=submit]]:ms-auto' : '[&_button[type=submit]]:self-end'
						]}
					/>
				{/key}
				{#if submitStart}
					<div
						class="absolute bottom-0 left-0 flex items-center"
						data-testid="task-form-submit-start"
					>
						{@render submitStart()}
					</div>
				{/if}
			</div>
		</fieldset>
	{:else}
		<p class="text-sm text-muted-foreground" data-testid="live-form-missing">
			{m.form_unavailable()}
		</p>
	{/if}

	<p class="sr-only" role="status">{submitting ? m.committing() : ''}</p>

	<!-- Built anew on each press: a message that did not change is shown and announced again. -->
	{#key submitPresses}
		{#if submitHold}
			<p
				class="text-sm"
				data-testid="task-submit-waits"
				role="alert"
				{@attach (el) => scrollFormIntoView(el)}
			>
				{submitHold}
			</p>
		{/if}

		{#if submitErrors.length > 0}
			<div
				class="text-sm text-destructive"
				data-testid="task-submit-error"
				role="alert"
				{@attach (el) => {
					// Untracked: the page must not jump here by itself when the hold ends.
					if (untrack(() => submitHold) === null) scrollFormIntoView(el);
				}}
			>
				<ul class="m-0 grid list-none gap-1 p-0">
					{#each submitErrors as line (line)}
						<li>{line}</li>
					{/each}
				</ul>
			</div>
		{/if}
	{/key}
</section>

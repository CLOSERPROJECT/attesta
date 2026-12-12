<script lang="ts">
	import { onMount } from 'svelte';

	import * as m from '#lib/paraglide/messages.js';

	import { p } from '../router/index.js';
	import { hrefOrgTarget } from '../router/navigate-target.js';
	import { timelineRecapCache } from './timeline/timeline-recap-cache.svelte.js';
	import TimelineManyRecap from './timeline/timeline-many-recap.svelte';
	import { draftAddressForTask } from './drafts.js';
	import { streamInstanceLabel } from './nav-place.js';
	import { orgSession } from './org-app.svelte.js';
	import { fetchStreamTitle } from './stream-meta.js';
	import { normalizeTaskAddress, type TaskAddress } from './task-address.js';
	import WorklistJobLine from './worklist-job-line.svelte';
	import WorklistRow from './worklist-row.svelte';
	import {
		actNowRowKey,
		actNowRowsFromWorklist,
		availableRowTarget,
		taskRouteInstanceSegment,
		type ActNowRow
	} from './worklist-home.js';
	import { manySubmitRecapNeedsFetch, manySubmitRecapVisible } from './worklist-overview.js';

	type Props = {
		stream: string;
		instance: string;
	};

	let { stream, instance }: Props = $props();

	let streamTitle = $state('');

	onMount(() => {
		void orgSession.hydrate({ stream, instance });
		void fetchStreamTitle(stream).then((title) => {
			streamTitle = title;
		});
	});

	$effect(() => {
		orgSession.setScope({ stream, instance });
	});

	const actNow = $derived(actNowRowsFromWorklist(orgSession.result?.worklist));
	const drafts = $derived(orgSession.drafts);
	const scope = $derived({ stream, instance });
	const instanceLabel = $derived(
		streamInstanceLabel(orgSession.result?.worklist, instance) || instance
	);
	const titleText = $derived(streamTitle || stream);

	function rowAddress(row: Extract<ActNowRow, { kind: 'task' }>): TaskAddress {
		return normalizeTaskAddress({
			stream,
			instance,
			jobId: row.jobId,
			jobInstanceId: row.jobInstanceId,
			taskId: row.taskId
		});
	}

	$effect(() => {
		const s = stream;
		const i = instance;
		const rows = actNow;
		timelineRecapCache.beginScope(`home|${s}|${i}`);
		const addrs: TaskAddress[] = [];
		for (const row of rows) {
			if (row.kind !== 'task') continue;
			if (!manySubmitRecapNeedsFetch(row.submit, row.submissionCount)) continue;
			addrs.push(rowAddress(row));
		}
		if (addrs.length > 0) timelineRecapCache.enqueue(addrs);
	});

	function rowHasDirtyDraft(row: Extract<ActNowRow, { kind: 'task' }>): boolean {
		void drafts;
		const addr = draftAddressForTask({
			jobId: row.jobId,
			taskId: row.taskId,
			jobInstanceId: row.jobInstanceId
		});
		return orgSession.hasDirtyDraft(addr.taskPath, addr.draftBagInstanceKey);
	}
</script>

<div class="mx-auto max-w-3xl space-y-6" data-testid="org-shell">
	<header class="space-y-1" data-testid="instance-chrome">
		<p class="text-xs text-muted-foreground" data-testid="instance-chrome-stream">{titleText}</p>
		<p class="text-lg font-semibold text-foreground" data-testid="instance-chrome-label">
			{instanceLabel}
		</p>
	</header>

	{#if !orgSession.result && orgSession.loading}
		<p class="text-sm text-muted-foreground" data-testid="org-load-status">{m.loading()}</p>
	{:else if !orgSession.result && orgSession.error}
		<p class="text-sm text-red-700" data-testid="org-load-error" role="alert">
			{orgSession.error}
		</p>
	{:else if !orgSession.result}
		<p class="text-sm text-muted-foreground" data-testid="org-load-status">
			{m.not_loaded_yet()}
		</p>
	{/if}
	{#if orgSession.commitError}
		<p class="text-sm text-red-700" data-testid="org-commit-error" role="alert">
			{m.commit_denied()}: {orgSession.commitError}
		</p>
	{/if}
	{#if orgSession.committing}
		<p class="text-sm text-muted-foreground" data-testid="org-commit-status">{m.committing()}</p>
	{/if}

	{#if orgSession.result}
		<section class="space-y-3" data-testid="worklist-act-now">
			<ul class="flex flex-col gap-1">
				{#each actNow as row (actNowRowKey(row))}
					<li>
						{#if row.kind === 'task'}
							{@const addr = rowAddress(row)}
							<div class="flex flex-col gap-1">
								<WorklistRow
									data-testid="available-row"
									data-job-id={row.jobId}
									data-instance-id={row.jobInstanceId}
									data-task-id={row.taskId}
									ready
									showDraft={rowHasDirtyDraft(row)}
									accentColor={row.jobColor}
									href={hrefOrgTarget(availableRowTarget(row, scope))}
								>
									<p class="min-w-0 text-sm font-bold text-foreground">{row.title}</p>
									<WorklistJobLine
										class="mt-1"
										mode="progress"
										size="xs"
										jobId={row.jobId}
										jobTitle={row.jobTitle}
										label={row.instanceLabel}
										done={row.tasksDone}
										total={row.tasksTotal}
										progressTestId="available-progress"
									/>
								</WorklistRow>
								{#if manySubmitRecapVisible(row.submit)}
									<TimelineManyRecap
										address={addr}
										empty={!manySubmitRecapNeedsFetch(row.submit, row.submissionCount)}
										data-testid="home-many-recap"
									/>
								{/if}
							</div>
						{:else}
							<WorklistRow
								data-testid="can-start-row"
								data-job-id={row.jobId}
								accentColor={row.jobColor}
								href={p('/:stream/i/:instance/:jobId/:jobInstanceId/:taskId', {
									params: {
										stream,
										instance,
										jobId: row.jobId,
										jobInstanceId: taskRouteInstanceSegment(''),
										taskId: row.firstTaskId
									}
								})}
							>
								<WorklistJobLine
									mode="start"
									size="sm"
									jobId={row.jobId}
									jobTitle={row.jobTitle}
									label={row.startLabel}
								/>
							</WorklistRow>
						{/if}
					</li>
				{:else}
					<li>
						<WorklistRow data-testid="act-now-empty" class="text-sm text-muted-foreground">
							{m.no_available_tasks()}
						</WorklistRow>
					</li>
				{/each}
			</ul>
		</section>
	{/if}
</div>

<script lang="ts">
	import TimelineManyRecap from '../org/timeline/timeline-many-recap.svelte';
	import {
		createTimelineRecapCache,
		setTimelineRecapCache
	} from '../org/timeline/timeline-recap-cache.svelte.js';
	import ManyRecapDoneBand from '../org/timeline/many-recap-done-band.svelte';
	import { normalizeTaskAddress, type TaskAddress } from '../org/task-address.js';
	import {
		EMPTY_TASK_RECAP_TABLE,
		type TaskRecapPort,
		type TaskRecapTable
	} from '../org/task-recap-port.js';
	import '../org/timeline/org-timeline.css';
	import LabActiveSubstepShell from './lab-active-substep-shell.svelte';

	type LabRow = {
		id: string;
		label: string;
		note: string;
		address: TaskAddress;
		/** Substep / plain column only — Inbox forced-empty. */
		empty?: boolean;
	};

	function addr(taskId: string): TaskAddress {
		return normalizeTaskAddress({
			stream: 'lab',
			instance: 'many-recap',
			jobId: 'lab',
			jobInstanceId: 'lab',
			taskId
		});
	}

	function tableWithRows(taskId: string, n: number): TaskRecapTable {
		return {
			mode: 'submission',
			columns: [
				{ key: 'sku', title: 'SKU' },
				{ key: 'qty', title: 'Qty' },
				{ key: 'lot', title: 'Lot' },
				{ key: 'location', title: 'Location' },
				{ key: 'status', title: 'Status' }
			],
			total: n,
			offset: 0,
			limit: n,
			rows: Array.from({ length: n }, (_, i) => {
				const ts = new Date(Date.UTC(2024, 0, n - i, 12)).toISOString();
				return {
					key: `${taskId}-${i}`,
					cells: {
						sku: `SKU-${i + 1}`,
						qty: i + 1,
						lot: `LOT-2024-${String(i + 1).padStart(3, '0')}`,
						location: `WH-AISLE-${i + 1}-BIN-12`,
						status: i % 2 === 0 ? 'Released' : 'Pending QC'
					},
					submissionId: ts,
					timestamp: ts,
					userId: 'lab',
					userName: 'Lab'
				};
			})
		};
	}

	const LAB_PAGE_SIZE = 5;
	const PAGED_TOTAL = 23;
	const pagedFull = tableWithRows('ready-paged', PAGED_TOTAL);

	function pagedSlice(offset: number): TaskRecapTable {
		return {
			...pagedFull,
			offset,
			limit: LAB_PAGE_SIZE,
			rows: pagedFull.rows.slice(offset, offset + LAB_PAGE_SIZE)
		};
	}

	/** Pages the ready-paged demo in memory; every other address never resolves. */
	const labFetch: TaskRecapPort = {
		fetch: (req) =>
			req.taskId === 'ready-paged'
				? Promise.resolve(pagedSlice(req.offset ?? 0))
				: new Promise<TaskRecapTable>(() => {})
	};

	const cache = createTimelineRecapCache({ taskRecap: labFetch });
	setTimelineRecapCache(cache);
	cache.beginStream('dev-many-recap');

	const rows: LabRow[] = [
		{
			id: 'forced-empty',
			label: 'forced-empty',
			note: 'Plain uses empty=true. Done-band never paints forced-empty (shows loading seed).',
			address: addr('forced-empty'),
			empty: true
		},
		{
			id: 'loading',
			label: 'loading',
			note: 'putLoading — no HTTP.',
			address: addr('loading')
		},
		{
			id: 'error',
			label: 'error',
			note: 'putError — no HTTP.',
			address: addr('error')
		},
		{
			id: 'ready-0',
			label: 'ready 0',
			note: 'putReady empty table.',
			address: addr('ready-0')
		},
		{
			id: 'ready-n',
			label: 'ready N',
			note: 'putReady with rows — Done side uses Done(N) shell; table stays open.',
			address: addr('ready-n')
		},
		{
			id: 'ready-paged',
			label: 'ready paged',
			note: `${PAGED_TOTAL} rows, ${LAB_PAGE_SIZE} per page — pager pages through the lab port; Done(N) shows the full total.`,
			address: addr('ready-paged')
		}
	];

	cache.putLoading(addr('forced-empty'));
	cache.putLoading(addr('loading'));
	cache.putError(addr('error'), 'Lab seeded error');
	cache.putReady(addr('ready-0'), EMPTY_TASK_RECAP_TABLE);
	cache.putReady(addr('ready-n'), tableWithRows('ready-n', 3));
	cache.putReady(addr('ready-paged'), pagedSlice(0));
</script>

<div
	class="org-timeline-page mx-auto grid w-full max-w-6xl gap-8 bg-[var(--org-elev-0)] p-6"
	data-testid="dev-many-recap-lab"
>
	<header class="grid gap-1">
		<h1 class="text-lg font-semibold text-foreground">Many-recap lab</h1>
		<p class="text-sm text-muted-foreground">
			Left: plain TimelineManyRecap (substep, no form). Right: ManyRecapDoneBand with composerVisible.
			Each demo sits in open todo-substep chrome.
		</p>
	</header>

	{#each rows as row (row.id)}
		<section class="grid gap-3 border-b border-border pb-8" data-testid={`lab-row-${row.id}`}>
			<div class="grid gap-0.5">
				<h2 class="text-sm font-semibold text-foreground">{row.label}</h2>
				<p class="text-xs text-muted-foreground">{row.note}</p>
			</div>
			<div class={['grid gap-4', 'md:grid-cols-2 md:items-start md:gap-x-4 md:gap-y-2']}>
				<p class={['text-xs font-medium tracking-wide text-muted-foreground uppercase', 'order-1']}>
					Plain (substep)
				</p>
				<p
					class={[
						'text-xs font-medium tracking-wide text-muted-foreground uppercase',
						'order-3 md:order-2'
					]}
				>
					Done band (composerVisible)
				</p>
				<div class={['min-w-0', 'order-2 md:order-3']}>
					<LabActiveSubstepShell mark="1.1" title={`Plain · ${row.label}`}>
						<TimelineManyRecap
							address={row.address}
							empty={row.empty ?? false}
							muted={false}
							data-testid={`lab-plain-${row.id}`}
						/>
					</LabActiveSubstepShell>
				</div>
				<div class={['min-w-0', 'order-4']}>
					<LabActiveSubstepShell mark="1.2" title={`Done band · ${row.label}`} composerOpen={true}>
						<ManyRecapDoneBand
							address={row.address}
							composerVisible={true}
							bandTestId={`lab-done-band-${row.id}`}
							recapTestId={`lab-done-recap-${row.id}`}
						/>
					</LabActiveSubstepShell>
				</div>
			</div>
		</section>
	{/each}
</div>

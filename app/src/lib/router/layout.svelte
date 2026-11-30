<script lang="ts">
	import type { Snippet } from 'svelte';
	import { onMount } from 'svelte';

	import ArrowLeft from '@lucide/svelte/icons/arrow-left';
	import Moon from '@lucide/svelte/icons/moon';
	import Scan from '@lucide/svelte/icons/scan';
	import Sun from '@lucide/svelte/icons/sun';

	import attestaMark from '#lib/assets/attesta-mark.svg';
	import * as m from '#lib/paraglide/messages.js';
	import { boardShellChrome } from '#lib/org/board/board-shell-chrome.svelte.js';
	import { orgSession } from '#lib/org/org-app.svelte.js';
	import OrgToast from '#lib/org/org-toast.svelte';
	import ScanDialog from '#lib/org/scan-dialog.svelte';
	import { createHttpQrResolvePort } from '#lib/org/http-qr-resolve-port.js';
	import {
		orgRouteCoordsFromPath,
		navPlaceKindFromRoute,
		resolveNavPlace
	} from '#lib/org/nav-place.js';
	import { navRoleBadgesFromLoad } from '#lib/org/nav-role-badges.js';
	import NavRoles from '#lib/org/nav-roles.svelte';
	import { normalizeTaskAddress } from '#lib/org/task-address.js';
	import { runQrScan } from '#lib/org/qr-scan-flow.js';
	import { orgToast } from '#lib/org/toast.svelte.js';
	import { Button, buttonVariants } from '#lib/shadcn/ui/button/index.js';
	import { Checkbox } from '#lib/shadcn/ui/checkbox/index.js';
	import { Label } from '#lib/shadcn/ui/label/index.js';
	import { cn } from '#lib/shadcn/utils.js';
	import { navigateOrgTarget } from '#lib/router/navigate-target.js';
	import { route } from '#lib/router/index.js';
	import { toggleTheme } from '#lib/theme.js';

	import '#lib/org/timeline/org-timeline.css';

	let { children }: { children: Snippet } = $props();

	const coords = $derived(orgRouteCoordsFromPath({ pathname: route.pathname }));
	const placeKind = $derived(navPlaceKindFromRoute({ pathname: route.pathname }));
	const addr = $derived(
		normalizeTaskAddress({
			stream: coords.stream,
			instance: coords.instance,
			jobId: coords.jobId,
			jobInstanceId: coords.jobInstanceId,
			taskId: coords.taskId
		})
	);

	const place = $derived(
		resolveNavPlace({
			kind: placeKind,
			stream: coords.stream,
			instance: coords.instance,
			jobId: addr.jobId,
			jobInstanceId: addr.jobInstanceId,
			taskId: placeKind === 'task' ? addr.taskId : '',
			provisionalJob: placeKind === 'task' ? addr.provisionalJob : placeKind === 'play',
			worklist: orgSession.result?.worklist
		})
	);

	const roleBadges = $derived(
		navRoleBadgesFromLoad({
			roles: orgSession.result?.roles,
			roleBadges: orgSession.result?.roleBadges
		})
	);

	const boardChrome = $derived(boardShellChrome.active);

	const qrPort = createHttpQrResolvePort();
	let scanOpen = $state(false);
	let scanBusy = $state(false);
	let isDark = $state(false);

	async function handleRaw(raw: string) {
		if (scanBusy || !coords.stream) return;
		scanBusy = true;
		try {
			await runQrScan(
				{
					resolve: qrPort.resolve,
					stream: coords.stream,
					instance: coords.instance || undefined,
					drafts: orgSession,
					navigate: navigateOrgTarget,
					toast: (message) => orgToast.show(message)
				},
				raw
			);
		} finally {
			scanBusy = false;
		}
	}

	onMount(() => {
		isDark = document.documentElement.classList.contains('dark');
		if (
			coords.stream &&
			coords.instance &&
			!orgSession.result &&
			!orgSession.loading
		) {
			void orgSession.hydrate({ stream: coords.stream, instance: coords.instance });
		}
	});

	$effect(() => {
		const { stream, instance } = coords;
		if (!stream || !instance) return;
		if (placeKind !== 'home' && placeKind !== 'task') return;
		orgSession.setScope({ stream, instance });
	});
</script>

<div class="flex min-h-svh flex-col bg-background text-foreground">
	<nav
		class="flex shrink-0 items-center justify-between gap-3 border-b border-border px-4 py-3 text-sm"
		class:org-nav--board={boardChrome}
		data-testid="org-nav"
		data-board-chrome={boardChrome ? '1' : undefined}
	>
		<div class="flex min-w-0 items-center gap-2">
			{#if boardChrome}
				<header class="org-timeline-header flex min-w-0 items-center gap-2" data-testid="board-chrome">
					<Button
						href={boardShellChrome.dashboardHref}
						variant="outline"
						size="icon"
						class="shrink-0"
						aria-label={m.nav_back()}
						data-testid="board-chrome-back"
						data-sveltekit-reload
						rel="external"
						target="_self"
					>
						<ArrowLeft class="size-4" />
					</Button>
					<span class="timeline-header-line min-w-0">
						<span class="timeline-header-index" data-testid="board-chrome-stream">
							{boardShellChrome.streamTitle}
						</span>
						{#if boardShellChrome.instanceLabel}
							<span class="timeline-header-title" data-testid="board-chrome-label">
								{boardShellChrome.instanceLabel}
							</span>
						{/if}
						{#if boardShellChrome.instanceStatusChip}
							<span class="timeline-header-trail">
								<span
									class="status"
									data-status="completed"
									data-testid="board-chrome-status"
									aria-label={m.stream_status_done()}
								>
									{m.stream_status_done()}
								</span>
							</span>
						{/if}
					</span>
				</header>
			{:else if place.showBack}
				<Button
					type="button"
					variant="outline"
					size="icon"
					aria-label={m.nav_back()}
					data-testid="nav-back"
					onclick={() => navigateOrgTarget(place.backTarget)}
				>
					<ArrowLeft class="size-4" />
				</Button>
				<div class="min-w-0 text-left" data-testid="nav-place">
					{#if place.jobTitleLine}
						<p class="truncate text-xs text-muted-foreground" data-testid="nav-place-job-title">
							{place.jobTitleLine}
						</p>
					{/if}
					<p class="truncate font-semibold text-foreground" data-testid="nav-place-primary">
						{place.primaryLabel}
					</p>
				</div>
			{:else}
				<a
					href="/"
					class="inline-flex min-w-0 items-center gap-1 text-foreground no-underline hover:no-underline"
					data-testid="nav-brand"
				>
					<img
						src={attestaMark}
						alt=""
						aria-hidden="true"
						width="32"
						height="32"
						class="size-8 shrink-0 -translate-y-0.5 object-contain"
					/>
					<span class="text-base font-semibold leading-none tracking-[0.01em]">
						{m.brand_attesta()}
					</span>
				</a>
			{/if}
		</div>

		<div class="flex shrink-0 items-center gap-2">
			{#if boardChrome}
				<div class="stream-show-all-filter">
					{#if boardShellChrome.showAllFilterVisible}
						<Label
							class={cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'cursor-pointer')}
						>
							<Checkbox
								class="js-show-all-filter border-foreground/35 bg-background shadow-none"
								bind:checked={() => boardShellChrome.showAll, (v) => boardShellChrome.setShowAll(!!v)}
								data-testid="show-all-filter"
							/>
							{m.show_all()}
						</Label>
					{/if}
					{#if boardShellChrome.dppRevealButtonVisible}
						<Button
							type="button"
							variant="outline"
							size="sm"
							data-testid="org-board-dpp-reveal"
							aria-expanded={boardShellChrome.passportsAsideVisible}
							aria-pressed={boardShellChrome.passportsAsideVisible}
							onclick={() => boardShellChrome.togglePassportsAside()}
						>
							{m.org_board_dpp_button({ count: boardShellChrome.passportCount })}
						</Button>
					{/if}
				</div>
			{/if}
			{#if roleBadges.length > 0}
				<NavRoles badges={roleBadges} />
			{/if}
			<Button
				type="button"
				variant="outline"
				size="icon"
				aria-label={isDark ? m.theme_to_light() : m.theme_to_dark()}
				title={isDark ? m.theme_to_light() : m.theme_to_dark()}
				data-testid="theme-toggle"
				onclick={() => {
					const next = toggleTheme();
					isDark = next === 'dark';
				}}
			>
				{#if isDark}
					<Sun class="size-4" />
				{:else}
					<Moon class="size-4" />
				{/if}
			</Button>
			{#if coords.stream}
				<Button
					type="button"
					variant="outline"
					size="sm"
					aria-label={m.nav_scan()}
					data-testid="nav-scan"
					disabled={scanBusy}
					onclick={() => {
						scanOpen = true;
					}}
				>
					<Scan class="size-4" />
					{m.nav_scan()}
				</Button>
			{/if}
		</div>
	</nav>

	<main class="flex min-h-0 flex-1 flex-col">
		{@render children()}
	</main>

	<ScanDialog
		open={scanOpen}
		busy={scanBusy}
		onOpenChange={(next) => {
			scanOpen = next;
		}}
		onScan={handleRaw}
	/>
	<OrgToast />
</div>

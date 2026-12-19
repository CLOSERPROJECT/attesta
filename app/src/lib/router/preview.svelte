<script lang="ts">
	import { tick } from 'svelte';
	import OrgTimeline from '../org/timeline/org-timeline.svelte';
	import type { TimelineRoute } from '../org/timeline/timeline-session.svelte.js';
	import { orgRouteCoordsFromPath } from '../org/nav-place.js';
	import { notifyPaintReady } from '../preview-handshake.js';
	import { route } from './index.js';

	const coords = $derived(orgRouteCoordsFromPath({ pathname: route.pathname }));
	const stream = $derived(coords.stream);
	const timelineRoute = $derived.by((): TimelineRoute | null =>
		stream ? { kind: 'preview', stream } : null
	);

	let notified = false;

	async function onPaintReady() {
		if (notified) return;
		notified = true;
		await tick();
		notifyPaintReady();
	}

	$effect(() => {
		if (timelineRoute) return;
		void onPaintReady();
	});
</script>

{#if timelineRoute}
	<OrgTimeline route={timelineRoute} {onPaintReady} />
{:else}
	<p class="text-sm text-muted-foreground" data-testid="preview-missing">Missing stream.</p>
{/if}

<script lang="ts">
	import { tick } from 'svelte';
	import OrgTimeline from '../org/timeline/org-timeline.svelte';
	import type { TimelineScope } from '../org/timeline/timeline-session.svelte.js';
	import { orgRouteCoordsFromPath } from '../org/nav-place.js';
	import { route } from './index.js';

	/** Host stream dialog listens for this before revealing the iframe. */
	const PREVIEW_READY_TYPE = 'attesta:org-preview-ready';
	const PREVIEW_READY_SOURCE = 'attesta-org-preview';

	const coords = $derived(orgRouteCoordsFromPath({ pathname: route.pathname }));
	const stream = $derived(coords.stream);
	const scope = $derived.by((): TimelineScope | null =>
		stream ? { kind: 'boot', stream, preview: true } : null
	);

	let notified = false;

	async function onPaintReady() {
		if (notified) return;
		if (typeof window === 'undefined' || window.parent === window) return;
		notified = true;
		await tick();
		window.parent.postMessage(
			{ type: PREVIEW_READY_TYPE, source: PREVIEW_READY_SOURCE },
			window.location.origin
		);
	}

	$effect(() => {
		if (scope) return;
		void onPaintReady();
	});
</script>

{#if scope}
	<OrgTimeline {scope} onPaintReady={onPaintReady} />
{:else}
	<p class="text-sm text-muted-foreground" data-testid="preview-missing">Missing stream.</p>
{/if}

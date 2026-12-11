<script lang="ts">
	import OrgTimeline from '../org/timeline/org-timeline.svelte';
	import type { TimelineScope } from '../org/timeline/timeline-session.svelte.js';
	import { orgRouteCoordsFromPath } from '../org/nav-place.js';
	import { route } from './index.js';

	const coords = $derived(orgRouteCoordsFromPath({ pathname: route.pathname }));
	const stream = $derived(coords.stream);
	const scope = $derived.by((): TimelineScope | null =>
		stream ? { kind: 'boot', stream, preview: true } : null
	);
</script>

{#if scope}
	<OrgTimeline {scope} />
{:else}
	<p class="text-sm text-muted-foreground" data-testid="preview-missing">Missing stream.</p>
{/if}

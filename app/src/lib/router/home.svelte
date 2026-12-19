<script lang="ts">
	import OrgTimeline from '../org/timeline/org-timeline.svelte';
	import type { TimelineRoute } from '../org/timeline/timeline-session.svelte.js';
	import { orgRouteCoordsFromPath } from '../org/nav-place.js';
	import { route } from './index.js';

	const coords = $derived(orgRouteCoordsFromPath({ pathname: route.pathname }));
	const stream = $derived(coords.stream);
	const instance = $derived(coords.instance);
	const timelineRoute = $derived.by((): TimelineRoute | null =>
		stream && instance ? { kind: 'instance', stream, instance } : null
	);
</script>

{#if timelineRoute}
	<OrgTimeline route={timelineRoute} />
{:else}
	<p class="text-sm text-muted-foreground" data-testid="org-home-missing">
		Missing stream or instance.
	</p>
{/if}

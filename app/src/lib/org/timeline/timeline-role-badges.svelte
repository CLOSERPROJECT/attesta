<script lang="ts">
	import User from '@lucide/svelte/icons/user';

	import { timelineRoleBadgeLabel } from './timeline-role-badge-label.js';
	import type { TimelineRoleBadge } from './types.js';

	type Props = {
		badges: TimelineRoleBadge[];
	};

	let { badges }: Props = $props();
</script>

<span class="timeline-role-badges">
	{#each badges as badge (badge.id)}
		{@const label = timelineRoleBadgeLabel(badge)}
		<span
			class="timeline-role-pill"
			title={label}
			data-role-palette={badge.palette || 'fallback'}
			data-testid="timeline-role-badge"
		>
			<User class="timeline-role-pill__icon" aria-hidden="true" />
			<span class="timeline-role-pill__label">{label}</span>
		</span>
	{/each}
</span>

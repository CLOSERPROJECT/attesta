<script lang="ts">
	import User from '@lucide/svelte/icons/user';

	import * as Popover from '#lib/shadcn/ui/popover/index.js';

	import { splitNavRoleBadges } from './nav-role-badges.js';
	import { timelineRoleBadgeLabel } from './timeline/timeline-role-badge-label.js';
	import type { TimelineRoleBadge } from './timeline/types.js';

	import './timeline/role-palette.css';
	import './timeline/role-pill.css';
	import './nav-roles.css';

	type Props = {
		badges: TimelineRoleBadge[];
	};

	let { badges }: Props = $props();

	const split = $derived(splitNavRoleBadges(badges));
</script>

{#if split.primary}
	<div
		class="role-chroma-scope"
		data-role-palette={split.primary.palette || 'fallback'}
		data-testid="nav-roles"
	>
		<User class="nav-roles-icon" aria-hidden="true" />
		<span data-testid="nav-role-chip">
			{timelineRoleBadgeLabel(split.primary)}
		</span>
		{#if split.overflow.length > 0}
			<Popover.Root>
				<Popover.Trigger type="button" data-testid="nav-roles-more">
					+{split.overflow.length}
				</Popover.Trigger>
				<Popover.Content class="role-chroma-scope w-auto min-w-0 p-2" align="end" sideOffset={6}>
					<div class="flex flex-col items-start gap-1" data-testid="nav-roles-overflow">
						{#each split.overflow as badge (badge.id)}
							<span
								class="timeline-role-pill"
								data-role-palette={badge.palette || 'fallback'}
								data-testid="nav-role-chip"
							>
								{timelineRoleBadgeLabel(badge)}
							</span>
						{/each}
					</div>
				</Popover.Content>
			</Popover.Root>
		{/if}
	</div>
{/if}

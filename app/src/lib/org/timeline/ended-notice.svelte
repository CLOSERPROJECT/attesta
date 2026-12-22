<script lang="ts">
	import * as m from '#lib/paraglide/messages.js';

	import { formatSubmissionTimestamp } from '../submission-table.js';
	import { scrollFormIntoView } from './scroll-form-into-view.js';
	import type { TimelineOutcome } from './types.js';

	type Props = {
		outcome: TimelineOutcome;
		class?: string;
	};

	let { outcome, class: className }: Props = $props();
</script>

<!-- The form that ended the work may stand far below, off a phone's screen. -->
<section
	class={[
		'mb-3 flex min-w-0 flex-col gap-1 rounded-md border border-border bg-muted px-3 py-2 text-sm wrap-anywhere',
		className
	]}
	data-testid="org-ended-notice"
	{@attach (el) => scrollFormIntoView(el)}
>
	<h2 class="m-0 text-sm font-semibold">{outcome.label}</h2>
	<p class="m-0 whitespace-pre-wrap">{outcome.reason}</p>
	<p class="m-0 text-xs text-muted-foreground">
		{m.ended_notice_by({ name: outcome.by, time: formatSubmissionTimestamp(outcome.at) })}
	</p>
	<p class="m-0">{m.ended_notice_no_passport()}</p>
</section>

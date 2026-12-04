<script lang="ts">
	import * as m from '#lib/paraglide/messages.js';

	import type { TaskAddress } from '../task-address.js';
	import BoardManyRecap from './board-many-recap.svelte';

	type Props = {
		address: TaskAddress;
		bandTestId?: string;
		recapTestId?: string;
	};

	let {
		address,
		bandTestId = 'embed-many-recap-band',
		recapTestId = 'embed-many-recap'
	}: Props = $props();
</script>

<section
	class="embed-many-recap-band grid min-w-0 gap-2 bg-transparent"
	data-testid={bandTestId}
	aria-label={m.embed_many_already_registered()}
>
	<BoardManyRecap {address} empty={false} data-testid={recapTestId} />
</section>

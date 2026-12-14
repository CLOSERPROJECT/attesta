import type { TaskAddress } from '../task-address.js';
import type { VisibleStep } from './timeline-model.svelte.js';

/** Leaf Task addresses under projected steps. BootPreview preload policy lives in `bootPreviewPresentation`. */
export function leafAddressesFromVisibleSteps(steps: VisibleStep[]): TaskAddress[] {
	return steps.flatMap((step) => {
		const leafs = [
			...(step.substeps ?? []),
			...(step.rows ?? []).flatMap((row) => row.substeps)
		];
		return leafs.flatMap((leaf) => (leaf.address ? [leaf.address] : []));
	});
}

import { describe, expect, test } from 'vitest';

import { TimelineNestCollapse } from './timeline-nest-collapse.svelte.js';

describe('TimelineNestCollapse', () => {
	// Epoch signals substep details only; steps/rows do not listen.
	test('collapseAll bumps epoch from 0', () => {
		const nest = new TimelineNestCollapse();
		expect(nest.epoch).toBe(0);
		nest.collapseAll();
		expect(nest.epoch).toBe(1);
		nest.collapseAll();
		expect(nest.epoch).toBe(2);
	});
});

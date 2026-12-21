import { describe, expect, test } from 'vitest';

import { bootPreviewPresentation } from './boot-preview-presentation.js';
import { nestOpenForShowAll, nestOpenOnPaint } from './timeline-nest-open.js';
import { defaultShowAllForStatus } from './timeline-presentation.js';
import type { TimelineView } from './types.js';

// The server stamps `expanded` for act-now only; done and preview boards open everything here.
function collapsedView(status: string): TimelineView {
	return {
		stream: 's',
		instance: 'i',
		label: 'L',
		status,
		steps: [
			{
				stepId: '1',
				title: 'Step',
				substepCount: 1,
				expanded: false,
				rows: [{ id: 'r1', label: 'Row', expanded: false, substeps: [] }]
			},
			{ stepId: '2', title: 'Step two', substepCount: 0, expanded: false }
		]
	};
}

const playOpen = (dtoExpanded: boolean) =>
	nestOpenOnPaint({
		dtoExpanded,
		hasProjectedChildren: false,
		nestInitiallyOpen: bootPreviewPresentation('instance').nestInitiallyOpen
	});

describe('done board nest open', () => {
	test('Show-all seeds on and opens every step and row', () => {
		const view = collapsedView('done');
		expect(defaultShowAllForStatus(view.status)).toBe(true);
		for (const step of view.steps) {
			expect(nestOpenForShowAll(playOpen(step.expanded), true)).toBe(true);
			for (const row of step.rows ?? []) {
				expect(nestOpenForShowAll(playOpen(row.expanded), true)).toBe(true);
			}
		}
	});
});

describe('boot preview nest open', () => {
	test('opens every step and row regardless of DTO expanded', () => {
		const view = collapsedView('');
		const { nestInitiallyOpen } = bootPreviewPresentation('preview');
		for (const step of view.steps) {
			expect(nestInitiallyOpen(step.expanded)).toBe(true);
			for (const row of step.rows ?? []) expect(nestInitiallyOpen(row.expanded)).toBe(true);
		}
	});
});

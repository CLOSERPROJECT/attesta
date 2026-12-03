import { describe, expect, test } from 'vitest';

import type { TimelineView } from '../timeline/types.js';
import { timelineRowIds } from './timeline-row-ids.js';

function view(rowsByStep: string[][]): TimelineView {
	return {
		stream: 's',
		instance: 'i',
		label: 'L',
		status: 'active',
		steps: rowsByStep.map((ids, i) => ({
			stepId: `step-${i}`,
			title: `Step ${i}`,
			substepCount: 0,
			expanded: false,
			rows: ids.map((id) => ({
				id,
				label: id,
				expanded: false,
				substeps: []
			}))
		}))
	};
}

describe('timelineRowIds', () => {
	test('returns [] for null/empty', () => {
		expect(timelineRowIds(null)).toEqual([]);
		expect(timelineRowIds(undefined)).toEqual([]);
		expect(timelineRowIds(view([]))).toEqual([]);
		expect(
			timelineRowIds({
				stream: 's',
				instance: 'i',
				label: 'L',
				status: 'active',
				steps: [{ stepId: 'a', title: 'A', substepCount: 0, expanded: false }]
			})
		).toEqual([]);
	});

	test('collects row ids across steps in order', () => {
		expect(timelineRowIds(view([['r1'], ['r2', 'r3']]))).toEqual(['r1', 'r2', 'r3']);
	});
});

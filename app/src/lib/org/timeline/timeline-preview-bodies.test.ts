import { describe, expect, test, vi } from 'vitest';

import type { TaskAddress } from '../task-address.js';
import { TimelineEmbedOpen } from './timeline-embed-open.svelte.js';
import { TimelineModel } from './timeline-model.svelte.js';
import { leafAddressesFromVisibleSteps } from './timeline-preview-bodies.js';
import type { TimelineView } from './types.js';

const stream = 'pv-recovery';
const instance = '';

function previewView(): TimelineView {
	return {
		stream,
		instance,
		label: stream,
		status: 'active',
		steps: [
			{
				stepId: '1',
				title: 'Ingresso',
				substepCount: 1,
				expanded: false,
				substeps: [
					{
						substepId: 'intake.register',
						title: 'Registrazione',
						status: 'upcoming',
						orgActionable: false,
						forMyRole: true,
						href: `/app/${stream}/new/intake/new/register`
					}
				]
			},
			{
				stepId: '2',
				title: 'Lavorazione',
				substepCount: 1,
				expanded: false,
				substeps: [
					{
						substepId: 'lot_processing.startLot',
						title: 'Apri lotto',
						status: 'upcoming',
						orgActionable: false,
						forMyRole: true,
						href: `/app/${stream}/new/lot_processing/new/startLot`
					}
				]
			}
		]
	};
}

describe('timeline preview body open policy', () => {
	test('leafAddressesFromVisibleSteps collects every addressed leaf', () => {
		const model = new TimelineModel({
			syncUrl: vi.fn(),
			embedOpen: new TimelineEmbedOpen()
		});
		model.setScope(stream, instance);
		model.setShowAll(true);
		model.setView(previewView());
		const addrs = leafAddressesFromVisibleSteps(model.visibleSteps);
		expect(addrs).toHaveLength(2);
		expect(addrs.map((a) => a.taskId).sort()).toEqual(['register', 'startLot']);
	});

	test('opening one preview leaf does not open siblings; collapseAll clears both', () => {
		const embed = new TimelineEmbedOpen();
		const model = new TimelineModel({ syncUrl: vi.fn(), embedOpen: embed });
		model.setScope(stream, instance);
		model.setShowAll(true);
		model.setView(previewView());
		const addrs = leafAddressesFromVisibleSteps(model.visibleSteps);
		const [a, b] = addrs as [TaskAddress, TaskAddress];

		expect(model.isBodyOpen(a)).toBe(false);
		expect(model.isBodyOpen(b)).toBe(false);

		model.setBodyOpen(a, true);
		expect(model.isBodyOpen(a)).toBe(true);
		expect(model.isBodyOpen(b)).toBe(false);

		model.collapseAllBodies();
		expect(model.isBodyOpen(a)).toBe(false);
		expect(model.isBodyOpen(b)).toBe(false);
	});
});

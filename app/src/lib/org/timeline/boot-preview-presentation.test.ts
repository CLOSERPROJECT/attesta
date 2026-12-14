import { describe, expect, test, vi } from 'vitest';

import type { TaskAddress } from '../task-address.js';
import { bootPreviewPresentation } from './boot-preview-presentation.js';
import { TimelineEmbedOpen } from './timeline-embed-open.svelte.js';
import { TimelineModel } from './timeline-model.svelte.js';
import type { TimelineView } from './types.js';

const stream = 'pv-recovery';

function previewView(): TimelineView {
	return {
		stream,
		instance: '',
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

describe('bootPreviewPresentation', () => {
	test('preview owns nest/leaf/body/lock policy', () => {
		const p = bootPreviewPresentation('preview');
		expect(p.active).toBe(true);
		expect(p.nestInitiallyOpen(false)).toBe(true);
		expect(p.nestInitiallyOpen(undefined)).toBe(true);
		expect(p.forceLeafLocked).toBe(true);
		expect(p.forceShowAll).toBe(true);
		expect(p.skipSoleActionableAutofocus).toBe(true);
		expect(p.orgActionable(true)).toBe(false);
		expect(p.chrome.markBoardPreview).toBe(true);
		expect(p.chrome.showBack).toBe(false);
		expect(p.chrome.allowShowAllFilter).toBe(false);
		expect(p.chrome.compactPagePad).toBe(true);
		expect(p.chrome.stickyToolbar).toBe(true);
		expect(p.chrome.timelineBottomSpacer).toBe(false);
	});

	test('boot and instance keep Play presentation', () => {
		for (const kind of ['boot', 'instance'] as const) {
			const p = bootPreviewPresentation(kind);
			expect(p.active).toBe(false);
			expect(p.nestInitiallyOpen(false)).toBe(false);
			expect(p.nestInitiallyOpen(true)).toBe(true);
			expect(p.forceLeafLocked).toBe(false);
			expect(p.forceShowAll).toBe(false);
			expect(p.skipSoleActionableAutofocus).toBe(false);
			expect(p.orgActionable(true)).toBe(true);
			expect(p.chrome.markBoardPreview).toBe(false);
			expect(p.chrome.showBack).toBe(true);
			expect(p.chrome.allowShowAllFilter).toBe(true);
			expect(p.chrome.timelineBottomSpacer).toBe(true);
		}
	});

	test('formPreloadAddresses: preview = all leaves; play = actionable', () => {
		const model = new TimelineModel({
			syncUrl: vi.fn(),
			embedOpen: new TimelineEmbedOpen()
		});
		model.setScope(stream, '');
		model.setShowAll(true);
		model.setView(previewView());

		const actionable: TaskAddress[] = [
			{
				stream,
				instance: '',
				jobId: 'intake',
				jobInstanceId: 'new',
				taskId: 'register',
				provisionalJob: true
			}
		];

		const previewAddrs = bootPreviewPresentation('preview').formPreloadAddresses({
			visibleSteps: model.visibleSteps,
			actionableAddresses: actionable
		});
		expect(previewAddrs.map((a) => a.taskId).sort()).toEqual(['register', 'startLot']);

		const bootAddrs = bootPreviewPresentation('boot').formPreloadAddresses({
			visibleSteps: model.visibleSteps,
			actionableAddresses: actionable
		});
		expect(bootAddrs).toEqual(actionable);
	});
});

import { describe, expect, test } from 'vitest';

import { taskBlockedReason, taskIsNotReady } from './task-blocked.js';
import type { Worklist } from './types.js';

const worklist: Worklist = {
	jobs: [
		{
			jobId: 'lot_processing',
			canStart: false,
			repeatable: true,
			taskIds: ['startLot', 'weigh'],
			tasks: [
				{ id: 'startLot', title: 'Apri lotto', roles: ['logistic'] },
				{ id: 'weigh', title: 'Pesa', roles: ['logistic'] }
			],
			instances: [
				{
					id: 'L1',
					label: 'L1',
					tasks: { startLot: 'done', weigh: 'upcoming' },
					blockedReasons: {
						weigh: 'Linea occupata: lotto L2 (camion T-A)'
					}
				}
			]
		}
	]
};

describe('taskBlockedReason', () => {
	test('returns authored reason for upcoming leaf', () => {
		expect(taskBlockedReason(worklist, 'lot_processing', 'L1', 'weigh')).toBe(
			'Linea occupata: lotto L2 (camion T-A)'
		);
	});

	test('null when leaf is ready/done or reason missing', () => {
		expect(taskBlockedReason(worklist, 'lot_processing', 'L1', 'startLot')).toBeNull();
		const bare: Worklist = {
			jobs: [
				{
					...worklist.jobs[0]!,
					instances: [
						{
							id: 'L1',
							label: 'L1',
							tasks: { startLot: 'done', weigh: 'upcoming' }
						}
					]
				}
			]
		};
		expect(taskBlockedReason(bare, 'lot_processing', 'L1', 'weigh')).toBeNull();
	});
});

describe('taskIsNotReady', () => {
	test('detects upcoming and idle leaves', () => {
		expect(taskIsNotReady(worklist, 'lot_processing', 'L1', 'weigh')).toBe(true);
		expect(taskIsNotReady(worklist, 'lot_processing', 'L1', 'startLot')).toBe(false);
		const idle: Worklist = {
			jobs: [
				{
					...worklist.jobs[0]!,
					instances: [{ id: 'L1', label: 'L1', tasks: { startLot: 'done', weigh: 'idle' } }]
				}
			]
		};
		expect(taskIsNotReady(idle, 'lot_processing', 'L1', 'weigh')).toBe(true);
	});
});

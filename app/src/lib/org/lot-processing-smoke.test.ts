import { describe, expect, test, vi } from 'vitest';

import type { CommitRequest, CommitResult } from './commit-port.js';
import { OrgSession } from './session.svelte.js';
import {
	emptyDomain,
	worklistJobFor,
	type Domain,
	type EntityMap,
	type LoadResult,
	type Submission,
	type Worklist
} from './types.js';

function entityMap(domain: Domain, kind: string): EntityMap {
	const value = domain[kind];
	if (value == null || Array.isArray(value)) return {};
	return value as EntityMap;
}

/** Live lot_processing Task ids — first weigh opens lot; peer many-submit + DPP lock. */
const lotProcessingTaskIds = ['weigh', 'markProgress', 'containerReg', 'closeLot', 'lock'];

type TaskStatus = 'todo' | 'active' | 'upcoming' | 'done';

function sub(
	jobId: string,
	taskId: string,
	jobInstanceId: string,
	facts: Record<string, unknown> = {}
): Submission {
	return {
		jobId,
		taskId,
		jobInstanceId,
		timestamp: 't',
		userId: 'ada',
		facts,
		entitiesTouched: []
	};
}

/**
 * Fixture Worklist — mirrors Go ProjectWorklist for this smoke path.
 * Peer many-submit Tasks gate on open lot (readyWhen); markProgress also
 * requires ≥1 weighted unfinished pallet ($exists(weight)); no Task groups.
 * Job instance id = lot id (minted on first weigh).
 */
function worklistFor(domain: Domain, canStartLotProcessing: boolean): Worklist {
	const lotInst = domain.jobInstances.find((i) => i.jobId === 'lot_processing');
	if (!lotInst) {
		return {
			jobs: [
				{
					jobId: 'intake',
					canStart: true,
					repeatable: true,
					taskIds: ['truckArrive', 'register', 'weightCheck'],
					tasks: [],
					instances: []
				},
				{
					jobId: 'lot_processing',
					canStart: canStartLotProcessing,
					repeatable: true,
					startLabel: 'Pesa bancali',
					taskIds: lotProcessingTaskIds,
					tasks: [],
					instances: []
				}
			]
		};
	}
	const lots = entityMap(domain, 'lot');
	const pallets = entityMap(domain, 'pallet');
	const tasks: Record<string, TaskStatus> = {
		weigh: 'upcoming',
		markProgress: 'upcoming',
		containerReg: 'upcoming',
		closeLot: 'upcoming',
		lock: 'upcoming'
	};
	const openLot = Object.values(lots).some((lot) => lot?.status === 'open');
	const openLotIds = new Set(
		Object.entries(lots)
			.filter(([, lot]) => lot?.status === 'open')
			.map(([id]) => id)
	);
	const hasWeightedUnfinishedPallet = Object.entries(pallets).some(
		([, facts]) =>
			openLotIds.has(String(facts?.lotId ?? '')) &&
			facts?.weight != null &&
			facts?.progress !== 'done'
	);

	tasks.weigh = openLot ? 'todo' : 'upcoming';
	tasks.markProgress = openLot && hasWeightedUnfinishedPallet ? 'todo' : 'upcoming';
	tasks.containerReg = openLot ? 'todo' : 'upcoming';
	tasks.closeLot = 'upcoming';
	const lotFacts = lots[lotInst.id];
	tasks.lock =
		lotFacts?.status === 'fullyProcessed' && lotFacts?.locked !== true ? 'todo' : 'upcoming';

	return {
		jobs: [
			{
				jobId: 'intake',
				canStart: true,
				repeatable: true,
				taskIds: ['truckArrive', 'register', 'weightCheck'],
				tasks: [],
				instances: []
			},
			{
				jobId: 'lot_processing',
				canStart: canStartLotProcessing,
				repeatable: true,
				startLabel: 'Pesa bancali',
				taskIds: lotProcessingTaskIds,
				tasks: [],
				instances: [
					{
						id: lotInst.id,
						label: lotInst.label,
						tasks
					}
				]
			}
		]
	};
}

describe('lot_processing Commit smoke (session + Worklist + leaf many-submit)', () => {
	test('intake gate then lot_processing through first weigh, markProgress, containerReg', async () => {
		const loadId = 'NO-261019-1';
		let domain: Domain = {
			...emptyDomain(),
			lot: {
				[loadId]: { client: 'NO', truckWeight: 900, zipTare: 50 }
			},
			pallet: {
				[`${loadId}.1`]: { lotId: loadId, weight: 400 },
				[`${loadId}.2`]: { lotId: loadId, weight: 450 }
			},
			jobInstances: [{ jobId: 'intake', id: '261019-1', label: '261019-1' }],
			submissions: [sub('intake', 'register', '261019-1')]
		};
		let worklist = worklistFor(domain, true);

		const commit = vi.fn(async (req: CommitRequest): Promise<CommitResult> => {
			let jobInstanceId = req.jobInstanceId;
			if (req.taskPath === 'lot_processing/weigh' && req.mint?.kind === 'startingNew') {
				const palletId = String(req.value.palletId ?? '');
				const pallets = entityMap(domain, 'pallet');
				const lotId = String(pallets[palletId]?.lotId ?? '');
				const lots = entityMap(domain, 'lot');
				domain = {
					...domain,
					lot: {
						...lots,
						[lotId]: { ...lots[lotId], status: 'open' }
					},
					jobInstances: [
						...domain.jobInstances,
						{
							jobId: 'lot_processing',
							id: lotId,
							label: `Lotto ${lotId}`
						}
					],
					submissions: [...domain.submissions, sub('lot_processing', 'weigh', lotId, req.value)]
				};
				jobInstanceId = lotId;
			} else if (req.taskPath === 'lot_processing/markProgress') {
				const progress = (req.value.progress ?? {}) as Record<string, string | null>;
				const pallet: EntityMap = { ...entityMap(domain, 'pallet') };
				for (const [id, cell] of Object.entries(progress)) {
					const facts = { ...(pallet[id] ?? {}) };
					if (cell === null) delete facts.progress;
					else facts.progress = cell;
					pallet[id] = facts;
				}
				domain = {
					...domain,
					pallet,
					submissions: [
						...domain.submissions,
						sub('lot_processing', 'markProgress', req.jobInstanceId, progress)
					]
				};
			} else if (req.taskPath === 'lot_processing/containerReg') {
				domain = {
					...domain,
					container: {
						'C-1': {
							weight: 120,
							material: 'Polvere di vetro',
							sourceLotId: loadId,
							incomplete: false
						},
						'C-2': {
							weight: 40,
							material: 'Plastica',
							sourceLotId: loadId,
							incomplete: false
						}
					},
					submissions: [
						...domain.submissions,
						sub('lot_processing', 'containerReg', req.jobInstanceId, req.value)
					]
				};
			}
			worklist = worklistFor(domain, true);
			const lotInst = worklistJobFor(worklist, 'lot_processing')?.instances[0];
			let nextTaskFormBundle: CommitResult['nextTaskFormBundle'] = null;
			let navigation: CommitResult['navigation'] = 'home';
			if (lotInst) {
				for (const taskId of lotProcessingTaskIds) {
					if (lotInst.tasks[taskId] !== 'todo') continue;
					nextTaskFormBundle = {
						jobId: 'lot_processing',
						taskId,
						jobInstanceId: lotInst.id,
						title: taskId,
						surface: 'live',
						schema: { type: 'object' },
						uiSchema: {},
						initialData: {},
						chrome: [],
						chromeFieldIds: [],
						sealFieldIds: [],
						bindings: { domain: {} }
					};
					navigation = 'task';
					break;
				}
			}
			return {
				org: 'feragame',
				jobInstanceId,
				worklist,
				navigation,
				nextTaskFormBundle
			};
		});

		const initial: LoadResult = {
			org: 'feragame',
			activeConfigVersion: '1',
			configId: 'feragame-config',
			userId: 'ada',
			displayName: 'Ada',
			roles: ['line', 'administration', 'logistic'],
			worklist,
			taskFormBundles: []
		};

		const session = new OrgSession({
			load: {
				load: async () => ({
					...initial,
					worklist,
					taskFormBundles: []
				})
			},
			commit: { commit },
			hydrate: false
		});
		session.result = { ...initial, worklist, taskFormBundles: [] };

		expect(worklistJobFor(session.result.worklist, 'lot_processing')?.canStart).toBe(true);

		expect(
			(
				await session.commit({
					stream: 'pv-recovery',
					taskPath: 'lot_processing/weigh',
					jobInstanceId: '',
					value: { palletId: `${loadId}.1`, weight: 400 },
					mint: { kind: 'startingNew' }
				})
			)?.jobInstanceId
		).toBe(loadId);

		expect(session.result?.worklist).toEqual(worklist);
		expect(entityMap(domain, 'lot')[loadId]?.status).toBe('open');
		const afterStart = worklistJobFor(session.result!.worklist, 'lot_processing')?.instances[0]
			?.tasks;
		expect(afterStart?.weigh).toBe('todo');
		expect(afterStart?.markProgress).toBe('todo');
		expect(afterStart?.containerReg).toBe('todo');

		expect(
			(
				await session.commit({
					stream: 'pv-recovery',
					taskPath: 'lot_processing/markProgress',
					jobInstanceId: loadId,
					value: {
						progress: {
							[`${loadId}.1`]: 'done',
							[`${loadId}.2`]: 'done'
						}
					}
				})
			)?.jobInstanceId
		).toBe(loadId);
		expect(
			worklistJobFor(session.result!.worklist, 'lot_processing')?.instances[0]?.tasks.markProgress
		).toBe('upcoming');
		expect(
			worklistJobFor(session.result!.worklist, 'lot_processing')?.instances[0]?.tasks.containerReg
		).toBe('todo');

		expect(
			(
				await session.commit({
					stream: 'pv-recovery',
					taskPath: 'lot_processing/containerReg',
					jobInstanceId: loadId,
					value: { material: 'polvereDiVetro', weight: 120 }
				})
			)?.jobInstanceId
		).toBe(loadId);
		expect(
			(
				await session.commit({
					stream: 'pv-recovery',
					taskPath: 'lot_processing/containerReg',
					jobInstanceId: loadId,
					value: { material: 'plastica', weight: 40 }
				})
			)?.jobInstanceId
		).toBe(loadId);

		const lotSubs = domain.submissions.filter(
			(s) => s.jobId === 'lot_processing' && s.jobInstanceId === loadId
		);
		expect(lotSubs.map((s) => s.taskId)).toEqual([
			'weigh',
			'markProgress',
			'containerReg',
			'containerReg'
		]);
		expect(Object.keys(entityMap(domain, 'container'))).toHaveLength(2);
		expect(entityMap(domain, 'lot')[loadId]?.status).toBe('open');
		expect(worklistJobFor(session.result!.worklist, 'lot_processing')?.canStart).toBe(true);
		expect(
			worklistJobFor(session.result!.worklist, 'lot_processing')?.instances[0]?.tasks.containerReg
		).toBe('todo');
		expect(
			worklistJobFor(session.result!.worklist, 'lot_processing')?.instances[0]?.tasks
		).not.toHaveProperty('openTurno');
		expect(
			worklistJobFor(session.result!.worklist, 'lot_processing')?.instances[0]?.tasks
		).not.toHaveProperty('closeTurno');
		expect(
			worklistJobFor(session.result!.worklist, 'lot_processing')?.instances[0]?.tasks
		).not.toHaveProperty('loadedExtracted');
		expect(
			worklistJobFor(session.result!.worklist, 'lot_processing')?.instances[0]?.tasks
		).not.toHaveProperty('palletWeight');
		expect(
			worklistJobFor(session.result!.worklist, 'lot_processing')?.instances[0]?.tasks
		).not.toHaveProperty('lineLoad');
	});
});

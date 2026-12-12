import type { TaskStatus, Worklist } from './types.js';
import { worklistJobFor } from './types.js';

/**
 * When a Task leaf is not ready (upcoming / idle), return authored blockedReason (pass-through)
 * or null when absent. Used so deep links stay on the Task page instead of
 * bouncing to instance home.
 */
export function taskBlockedReason(
	worklist: Worklist | null | undefined,
	jobId: string,
	jobInstanceId: string,
	taskId: string
): string | null {
	const job = worklistJobFor(worklist, jobId);
	if (!job) return null;
	const inst = job.instances.find((row) => row.id === jobInstanceId);
	if (!inst) return null;
	if (!isNotReady(inst.tasks[taskId])) return null;
	const reason = inst.blockedReasons?.[taskId]?.trim();
	return reason || null;
}

/** True when the addressed leaf is projected not ready (show blocked chrome). */
export function taskIsNotReady(
	worklist: Worklist | null | undefined,
	jobId: string,
	jobInstanceId: string,
	taskId: string
): boolean {
	const job = worklistJobFor(worklist, jobId);
	const inst = job?.instances.find((row) => row.id === jobInstanceId);
	return isNotReady(inst?.tasks[taskId]);
}

function isNotReady(status: TaskStatus | undefined): boolean {
	return status === 'upcoming' || status === 'idle';
}

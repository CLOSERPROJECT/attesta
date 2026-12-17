import { draftAddressForTask } from '../drafts.js';
import type { TaskAddress } from '../task-address.js';

/** Clear the session Draft bag and remount Form on a fresh generation. */
export function resetComposerDraft(
	address: TaskAddress,
	seed: Record<string, string>,
	deps: {
		clearDraft: (taskPath: string, draftBagInstanceKey: string) => void;
		beginFreshDraft: (addr: TaskAddress) => void;
	}
): void {
	const d = draftAddressForTask({
		jobId: address.jobId,
		taskId: address.taskId,
		jobInstanceId: address.jobInstanceId,
		seed: Object.keys(seed).length > 0 ? seed : undefined
	});
	deps.clearDraft(d.taskPath, d.draftBagInstanceKey);
	deps.beginFreshDraft(address);
}

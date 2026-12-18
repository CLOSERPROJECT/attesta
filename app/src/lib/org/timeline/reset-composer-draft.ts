import type { DraftAddress } from '../drafts.js';
import type { TaskAddress } from '../task-address.js';

/** Clear the session Draft bag and remount Form on a fresh generation. */
export function resetComposerDraft(
	address: TaskAddress,
	draft: DraftAddress,
	deps: {
		clearDraft: (taskPath: string, draftBagInstanceKey: string) => void;
		beginFreshDraft: (addr: TaskAddress) => void;
	}
): void {
	deps.clearDraft(draft.taskPath, draft.draftBagInstanceKey);
	deps.beginFreshDraft(address);
}

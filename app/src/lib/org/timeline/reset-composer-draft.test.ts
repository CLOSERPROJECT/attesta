import { describe, expect, test, vi } from 'vitest';

import type { TaskAddress } from '../task-address.js';
import { resetComposerDraft } from './reset-composer-draft.js';

const addr: TaskAddress = {
	stream: 'feragame',
	instance: '261102-1',
	jobId: 'intake',
	jobInstanceId: 'NIR-1',
	taskId: 'register',
	provisionalJob: false
};

describe('resetComposerDraft', () => {
	test('clears Draft bag then begins a fresh form draft', () => {
		const clearDraft = vi.fn();
		const beginFreshDraft = vi.fn();
		resetComposerDraft(addr, {}, { clearDraft, beginFreshDraft });
		expect(clearDraft).toHaveBeenCalledWith('intake/register', 'NIR-1');
		expect(beginFreshDraft).toHaveBeenCalledWith(addr);
		expect(clearDraft.mock.invocationCallOrder[0]).toBeLessThan(
			beginFreshDraft.mock.invocationCallOrder[0]!
		);
	});

	test('provisional + seed uses seed-derived bag key', () => {
		const provisional: TaskAddress = {
			...addr,
			jobInstanceId: '',
			provisionalJob: true
		};
		const clearDraft = vi.fn();
		const beginFreshDraft = vi.fn();
		resetComposerDraft(provisional, { client: 'ACME' }, { clearDraft, beginFreshDraft });
		expect(clearDraft).toHaveBeenCalledWith(
			'intake/register',
			'seed:client=ACME'
		);
		expect(beginFreshDraft).toHaveBeenCalledWith(provisional);
	});
});

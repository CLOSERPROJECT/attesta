import { describe, expect, test } from 'vitest';

import { resolveDraftAddress } from './drafts.js';
import { OrgSession } from './session.svelte.js';

const existing = { jobId: 'intake', taskId: 'register', jobInstanceId: 'NIR-1' };
const provisional = { ...existing, jobInstanceId: '' };

describe('resolveDraftAddress', () => {
	test('no seeds on an existing instance keys by jobInstanceId', () => {
		expect(resolveDraftAddress({ task: existing, openSeed: null })).toEqual({
			taskPath: 'intake/register',
			draftBagInstanceKey: 'NIR-1',
			seed: {}
		});
	});

	test('no seeds on a provisional Task keys the empty bag', () => {
		expect(resolveDraftAddress({ task: provisional, openSeed: null })).toEqual({
			taskPath: 'intake/register',
			draftBagInstanceKey: '',
			seed: {}
		});
	});

	test('href seed on a provisional Task keys a seed bag', () => {
		const r = resolveDraftAddress({
			task: provisional,
			hrefSeed: { client: 'ACME' },
			openSeed: null
		});
		expect(r.draftBagInstanceKey).toBe('seed:client=ACME');
		expect(r.seed).toEqual({ client: 'ACME' });
	});

	test('href seed wins over the open seed', () => {
		const r = resolveDraftAddress({
			task: provisional,
			hrefSeed: { client: 'ACME' },
			openSeed: { client: 'OTHER' }
		});
		expect(r.draftBagInstanceKey).toBe('seed:client=ACME');
		expect(r.seed).toEqual({ client: 'ACME' });
	});

	test('open seed alone on a provisional Task keys its seed bag', () => {
		const r = resolveDraftAddress({ task: provisional, openSeed: { lotId: 'L9' } });
		expect(r.draftBagInstanceKey).toBe('seed:lotId=L9');
		expect(r.seed).toEqual({ lotId: 'L9' });
	});

	test('open seed is ignored for an existing instance', () => {
		const r = resolveDraftAddress({ task: existing, openSeed: { lotId: 'L9' } });
		expect(r.draftBagInstanceKey).toBe('NIR-1');
		expect(r.seed).toEqual({});
	});

	test('href seed on an existing instance keeps the instance key but returns the seed', () => {
		const r = resolveDraftAddress({
			task: existing,
			hrefSeed: { client: 'ACME' },
			openSeed: null
		});
		expect(r.draftBagInstanceKey).toBe('NIR-1');
		expect(r.seed).toEqual({ client: 'ACME' });
	});

	test('empty-string href seed keys are dropped', () => {
		const r = resolveDraftAddress({
			task: provisional,
			hrefSeed: { '': 'x', client: 'ACME' },
			openSeed: null
		});
		expect(r.seed).toEqual({ client: 'ACME' });
		expect(r.draftBagInstanceKey).toBe('seed:client=ACME');

		const onlyEmpty = resolveDraftAddress({
			task: provisional,
			hrefSeed: { '': 'x' },
			openSeed: null
		});
		expect(onlyEmpty.seed).toEqual({});
		expect(onlyEmpty.draftBagInstanceKey).toBe('');
	});
});

describe('OrgSession.draftAddress', () => {
	test('remembered open seed on a provisional path addresses the bag setDraft writes', () => {
		const session = new OrgSession({ hydrate: false, storage: null, flushOnHide: false });
		session.rememberOpenSeed('intake/register', { lotId: 'L9' });

		const d = session.draftAddress(provisional);
		expect(d.draftBagInstanceKey).toBe('seed:lotId=L9');
		expect(d.seed).toEqual({ lotId: 'L9' });

		expect(session.hasDirtyDraft(d.taskPath, d.draftBagInstanceKey)).toBe(false);
		session.setDraft(d.taskPath, d.draftBagInstanceKey, { lotId: 'L9', client: 'ACME' });
		const again = session.draftAddress(provisional);
		expect(session.hasDirtyDraft(again.taskPath, again.draftBagInstanceKey)).toBe(true);
	});
});

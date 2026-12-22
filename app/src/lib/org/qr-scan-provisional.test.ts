import { describe, expect, test, vi } from 'vitest';

vi.mock('../router/index.js', () => ({
	p: (path: string, opts: { params: Record<string, string> }) =>
		`/app${path.replace(/:(\w+)/g, (_, key: string) => opts.params[key] ?? '')}`,
	navigate: vi.fn()
}));

import { hrefOrgTarget } from '../router/navigate-target.js';
import { createHttpQrResolvePort } from './http-qr-resolve-port.js';
import { parseQrResolveResult } from './qr-resolve-port.js';
import { runQrScan } from './qr-scan-flow.js';
import { OrgSession } from './session.svelte.js';
import { takeScanFocus } from './timeline/take-scan-focus.js';
import { TimelineEmbedOpen } from './timeline/timeline-embed-open.svelte.js';
import { TimelineModel } from './timeline/timeline-model.svelte.js';
import { parseTaskHref, readTimelineTaskFromSearch } from './timeline/timeline-url.js';
import type { PostCommitTarget } from './worklist-nav.js';

async function scan(body: unknown, instance?: string) {
	const session = new OrgSession({ hydrate: false, storage: null });
	const port = createHttpQrResolvePort({
		fetch: async () => new Response(JSON.stringify(body), { status: 200 })
	});
	let target: PostCommitTarget | null = null;
	const toast = vi.fn();
	await runQrScan(
		{
			resolve: port.resolve,
			stream: 'pv',
			instance,
			drafts: session,
			navigate: (next) => (target = next),
			toast
		},
		'P1'
	);
	const href = target ? hrefOrgTarget(target) : '';
	return { session, href, toast };
}

/** The timeline page the scan navigates to, then the card the server put there. */
function land(
	session: OrgSession,
	href: string,
	cardHref: string,
	stream: string,
	instance: string
) {
	const embed = new TimelineEmbedOpen();
	const model = new TimelineModel({ syncUrl: () => {}, embedOpen: embed });
	model.setScope(stream, instance);
	takeScanFocus(session, model, stream, instance);
	model.setFocusFromUrl(readTimelineTaskFromSearch(new URL(href, 'http://x').search)!);
	const card = parseTaskHref(cardHref, stream, instance)!;
	const bag = session.draftAddress(card.address, card.seed);
	return {
		open: embed.isOpen(card.address, card.seed),
		selected: model.isSelected(card.address, card.seed),
		draft: session.getDraft(bag.taskPath, bag.draftBagInstanceKey)
	};
}

const lot = {
	jobId: 'lot_processing',
	jobInstanceId: '',
	taskId: 'weigh',
	streamInstanceId: 'T1',
	seedField: 'lotId'
};

describe('scanning a pallet whose lot has not started', () => {
	test('lands on the lot’s first Task with the seed in its form', async () => {
		const { session, href, toast } = await scan(
			{ navigate: lot, seed: { palletId: 'L1.1', lotId: 'L1' } },
			'T1'
		);
		expect(toast).not.toHaveBeenCalled();
		expect(href).toBe('/app/pv/i/T1?task=lot_processing%2Fnew%2Fweigh');

		const got = land(
			session,
			href,
			'/app/pv/i/T1/lot_processing/new/weigh?seed.lotId=L1',
			'pv',
			'T1'
		);
		expect(got).toEqual({
			open: true,
			selected: true,
			draft: { palletId: 'L1.1', lotId: 'L1' }
		});
		expect(session.scanFocus).toBeNull();
	});

	test('leaves another lot’s row closed', async () => {
		const { session, href } = await scan(
			{ navigate: lot, seed: { palletId: 'L1.1', lotId: 'L1' } },
			'T1'
		);
		const other = land(
			session,
			href,
			'/app/pv/i/T1/lot_processing/new/weigh?seed.lotId=L2',
			'pv',
			'T1'
		);
		expect([other.selected, other.draft]).toEqual([false, null]);
	});

	test('waits for the timeline of its own stream instance', async () => {
		const { session } = await scan({ navigate: lot, seed: { lotId: 'L1' } }, 'T2');
		const select = vi.fn();
		takeScanFocus(session, { select }, 'pv', 'T2');
		expect(select).not.toHaveBeenCalled();
		expect(session.scanFocus).not.toBeNull();
	});

	test('a Task that starts a new stream instance lands on the Play board', async () => {
		const { session, href } = await scan({
			navigate: { jobId: 'intake', jobInstanceId: '', taskId: 'register' },
			seed: { plate: 'AB123' }
		});
		expect(href).toBe('/app/pv/new?task=intake%2Fnew%2Fregister');
		const got = land(session, href, '/app/pv/new/intake/new/register', 'pv', '');
		expect([got.open, got.draft]).toEqual([true, { plate: 'AB123' }]);
	});

	test.each([undefined, null, 7])('a job instance id of %o is still refused', (jobInstanceId) => {
		const got = parseQrResolveResult({ navigate: { ...lot, jobInstanceId } });
		expect(got.error?.code).toBe('invalid');
	});
});

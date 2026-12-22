import { render } from 'svelte/server';
import { describe, expect, test } from 'vitest';

import RecapCell from './recap-cell.svelte';
import { buildRecapOnceView, buildRecapViewModel, presentRecapCell } from './recap-presentation.js';
import type { TaskRecapCol, TaskRecapRow } from './task-recap-port.js';

function row(key: string, material?: string, incomplete?: boolean): TaskRecapRow {
	const cells: Record<string, unknown> = {};
	if (material !== undefined) cells.material = material;
	if (incomplete !== undefined) cells.incomplete = incomplete;
	return {
		key,
		cells,
		submissionId: key,
		timestamp: '2024-01-15T14:30:00Z',
		userId: 'ada',
		userName: 'Ada'
	};
}

const cols: TaskRecapCol[] = [
	{ key: 'material', title: 'Material' },
	{ key: 'incomplete', title: 'Incomplete', format: 'check' }
];

describe('recap-presentation', () => {
	test('presentRecapCell check hides false/absent', () => {
		expect(presentRecapCell(true, { format: 'check' })).toEqual({ mode: 'check', show: true });
		expect(presentRecapCell(false, { format: 'check' })).toEqual({ mode: 'check', show: false });
		expect(presentRecapCell(undefined, { format: 'check' })).toEqual({
			mode: 'check',
			show: false
		});
	});

	test('presentRecapCell default boolean keeps check/X', () => {
		expect(presentRecapCell(true)).toEqual({ mode: 'boolean', value: true });
		expect(presentRecapCell(false)).toEqual({ mode: 'boolean', value: false });
	});

	test('presentRecapCell text uses fact formatter', () => {
		expect(presentRecapCell('Glass')).toEqual({ mode: 'text', text: 'Glass' });
		expect(presentRecapCell(null)).toEqual({ mode: 'text', text: '—' });
	});

	test('objects and lists read as facts, in the authored order, not as JSON', () => {
		const labels = (value: unknown, order?: string[]) => {
			const cell = presentRecapCell(value, { order });
			return cell.mode === 'records' && cell.records.map((r) => r.map(({ name }) => name));
		};
		const row = { charlie: 'c', other: 1, site: { a: 1, b: 2 }, xray: 'x' };
		expect(labels([row, { xray: 1 }], ['xray', 'site', 'site.b', 'site.a', 'charlie'])).toEqual([
			['xray', 'site', 'charlie', 'other'],
			['xray']
		]);
		const site = presentRecapCell({ site: row.site }, { order: ['site', 'site.b', 'site.a'] });
		expect(JSON.stringify(site)).toMatch(/"name":"b".*"name":"a"/);
		expect(labels(row)).toEqual([['charlie', 'other', 'site', 'xray']]);

		const text = (value: unknown) => presentRecapCell(value);
		expect(text(['arsenic', 'silicon'])).toEqual({ mode: 'text', text: 'arsenic, silicon' });
		expect(text([])).toEqual({ mode: 'text', text: '—' });
		expect(text({})).toEqual({ mode: 'text', text: '—' });
		expect(labels([{ a: 1 }, {}])).toEqual([['a']]);
		expect(text([[1, 2]])).toEqual({ mode: 'text', text: '[[1,2]]' });
	});

	test('buildRecapViewModel presents rows in order', () => {
		const rows = [row('a', 'Glass', true), row('b', 'Plastic', false)];
		const vm = buildRecapViewModel(
			{ mode: 'entity', columns: cols, rows, total: rows.length, offset: 0, limit: 7 },
			'en-US'
		);
		expect(vm.columns).toEqual([
			{ key: 'material', title: 'Material' },
			{ key: 'incomplete', title: 'Incomplete' }
		]);
		expect(vm.showLinksColumn).toBe(false);
		expect(vm.colCount).toBe(4);
		expect(vm.rows.map((r) => r.key)).toEqual(['a', 'b']);
		const first = vm.rows[0];
		expect(first?.user).toBe('Ada');
		expect(first?.timestamp).toMatch(/2024/);
		expect(first?.cells).toEqual([
			{ mode: 'text', text: 'Glass' },
			{ mode: 'check', show: true }
		]);
	});

	test('buildRecapViewModel showLinksColumn and colCount', () => {
		const withLink = {
			...row('a', 'Glass'),
			links: [{ label: 'Open', url: 'https://example.com', action: 'link' as const }]
		};
		const vm = buildRecapViewModel(
			{ mode: 'entity', columns: cols, rows: [withLink], total: 1, offset: 0, limit: 7 },
			'en-US'
		);
		expect(vm.showLinksColumn).toBe(true);
		expect(vm.colCount).toBe(5);
		expect(vm.rows[0]?.links).toHaveLength(1);
	});

	test('buildRecapOnceView presents the same cell law', () => {
		const { columns, row: presented } = buildRecapOnceView(
			cols,
			row('once-1', 'Glass', false),
			'en-US'
		);
		expect(columns).toEqual([
			{ key: 'material', title: 'Material' },
			{ key: 'incomplete', title: 'Incomplete' }
		]);
		expect(presented.cells).toEqual([
			{ mode: 'text', text: 'Glass' },
			{ mode: 'check', show: false }
		]);
		expect(presented.user).toBe('Ada');
	});

	describe('files', () => {
		const file = (fileId: string) => ({
			fileId,
			name: `${fileId}.pdf`,
			type: 'application/pdf',
			size: 2048,
			sha256: 'ab'
		});
		const html = (value: unknown, titles?: Record<string, string>) =>
			render(RecapCell, {
				props: {
					cell: presentRecapCell(value, { titles }),
					fileScope: { stream: 's', instance: 'J-1' }
				}
			}).body;

		test('one, a list, and inside the rows of a list are links with name and size', () => {
			for (const [value, names] of [
				[file('a'), ['a']],
				[[file('a')], ['a']],
				[
					[file('a'), file('b')],
					['a', 'b']
				],
				[{ plan: file('a') }, ['a']],
				[[{ plan: file('a') }, {}, 'x'], ['a']],
				[
					[{ panelId: 'P1', shot: file('a'), reports: [file('b')] }, { panelId: 'P2' }],
					['a', 'b']
				]
			] as const) {
				const body = html(value);
				const links = [...body.matchAll(/<a [^>]*href="([^"]*)"[^>]*>([^<]*)/g)];
				expect(links.map(([, href, text]) => [href, text])).toEqual(
					names.map((n) => [`/api/org/files/${n}?stream=s&amp;instance=J-1`, `${n}.pdf`])
				);
				expect(body.match(/2 KB/g)).toHaveLength(names.length);
				expect(body).toContain('target="_blank"');
				expect(body).not.toContain('sha256');
				expect(body).not.toContain('[object');
			}
		});

		test('the other facts of the row stay', () => {
			const body = html([{ panelId: 'P1', shot: file('a') }]);
			expect(body).toMatch(/<dt[^>]*>panelId<\/dt>/);
			expect(body).toContain('P1');
		});

		test('properties have their authored titles at any depth, or else their name', () => {
			const body = html(
				[{ shot: file('a'), spare: file('b'), site: { rows: [{ kg: 3, plan: file('c') }] } }],
				{ shot: 'Photo', spare: 'Photo', 'site.rows.kg': 'Peso', kg: 'Wrong' }
			);
			const labels = [...body.matchAll(/<dt[^>]*>([^<]*)<\/dt>/g)].map(([, label]) => label);
			expect(labels).toEqual(['Photo', 'Photo', 'site', 'rows', 'Peso', 'plan']);
		});
	});
});

import { describe, expect, test } from 'vitest';

import {
	buildRecapOnceView,
	buildRecapViewModel,
	presentRecapCell,
	recapGroupValueKey
} from './recap-presentation.js';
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
		expect(presentRecapCell(true, 'check')).toEqual({ mode: 'check', show: true });
		expect(presentRecapCell(false, 'check')).toEqual({ mode: 'check', show: false });
		expect(presentRecapCell(undefined, 'check')).toEqual({ mode: 'check', show: false });
	});

	test('presentRecapCell default boolean keeps check/X', () => {
		expect(presentRecapCell(true)).toEqual({ mode: 'boolean', value: true });
		expect(presentRecapCell(false)).toEqual({ mode: 'boolean', value: false });
	});

	test('presentRecapCell text uses fact formatter', () => {
		expect(presentRecapCell('Glass')).toEqual({ mode: 'text', text: 'Glass' });
		expect(presentRecapCell(null)).toEqual({ mode: 'text', text: '—' });
	});

	test('recapGroupValueKey treats absent/null as empty', () => {
		expect(recapGroupValueKey(undefined)).toBe('');
		expect(recapGroupValueKey(null)).toBe('');
		expect(recapGroupValueKey('Glass')).toBe('Glass');
		expect(recapGroupValueKey(false)).toBe('false');
	});

	test('buildRecapViewModel without groupBy is rows only', () => {
		const rows = [row('a', 'Glass', true), row('b', 'Plastic', false)];
		const vm = buildRecapViewModel(
			{ mode: 'entity', columns: cols, rows },
			'en-US'
		);
		expect(vm.columns).toEqual([
			{ key: 'material', title: 'Material' },
			{ key: 'incomplete', title: 'Incomplete' }
		]);
		expect(vm.showLinksColumn).toBe(false);
		expect(vm.colCount).toBe(4);
		expect(vm.segments.map((s) => (s.kind === 'group' ? `h:${s.label}` : `r:${s.row.key}`))).toEqual([
			'r:a',
			'r:b'
		]);
		const first = vm.segments[0];
		expect(first?.kind).toBe('row');
		if (first?.kind === 'row') {
			expect(first.row.user).toBe('Ada');
			expect(first.row.timestamp).toMatch(/2024/);
			expect(first.row.cells).toEqual([
				{ mode: 'text', text: 'Glass' },
				{ mode: 'check', show: true }
			]);
		}
	});

	test('buildRecapViewModel inserts headers on group value change', () => {
		const rows = [
			row('g1', 'Glass', true),
			row('g2', 'Glass', false),
			row('p1', 'Plastic', false),
			row('empty')
		];
		const vm = buildRecapViewModel(
			{ mode: 'entity', columns: cols, rows, groupBy: 'material' },
			'en-US'
		);
		expect(vm.segments.map((s) => (s.kind === 'group' ? `h:${s.label}` : `r:${s.row.key}`))).toEqual([
			'h:Glass',
			'r:g1',
			'r:g2',
			'h:Plastic',
			'r:p1',
			'h:—',
			'r:empty'
		]);
		const incompleteCells = vm.segments
			.filter((s): s is Extract<typeof s, { kind: 'row' }> => s.kind === 'row')
			.map((s) => s.row.cells[1]);
		expect(incompleteCells).toEqual([
			{ mode: 'check', show: true },
			{ mode: 'check', show: false },
			{ mode: 'check', show: false },
			{ mode: 'check', show: false }
		]);
	});

	test('buildRecapViewModel skips in-row headers when server groups (tabs) are present', () => {
		const rows = [row('g1', 'Glass', true), row('g2', 'Glass', false)];
		const vm = buildRecapViewModel(
			{
				mode: 'entity',
				columns: cols,
				rows,
				groupBy: 'material',
				groups: [{ key: 'glass', label: 'Glass', count: 2 }],
				group: 'glass'
			},
			'en-US'
		);
		expect(vm.segments.map((s) => (s.kind === 'group' ? `h:${s.label}` : `r:${s.row.key}`))).toEqual([
			'r:g1',
			'r:g2'
		]);
	});

	test('buildRecapViewModel showLinksColumn and colCount', () => {
		const withLink = {
			...row('a', 'Glass'),
			links: [{ label: 'Open', url: 'https://example.com', action: 'link' as const }]
		};
		const vm = buildRecapViewModel(
			{ mode: 'entity', columns: cols, rows: [withLink] },
			'en-US'
		);
		expect(vm.showLinksColumn).toBe(true);
		expect(vm.colCount).toBe(5);
		const seg = vm.segments[0];
		expect(seg?.kind).toBe('row');
		if (seg?.kind === 'row') expect(seg.row.links).toHaveLength(1);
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
});

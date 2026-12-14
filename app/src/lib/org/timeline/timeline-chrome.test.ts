import { describe, expect, test } from 'vitest';

import type { TaskStatus } from '../types.js';
import {
	isActNow,
	nestChromeAttrs,
	pageChromeAttrs,
	type NestChromeInput
} from './timeline-chrome.js';

const statuses: TaskStatus[] = ['todo', 'active', 'upcoming', 'idle', 'done'];

const nest = (over: Partial<NestChromeInput> = {}) =>
	nestChromeAttrs({
		nest: 'substep',
		status: 'done',
		open: false,
		pageActNowOpen: false,
		containsOpenActNow: false,
		archive: false,
		...over
	});

describe('isActNow', () => {
	test.each([
		['todo', true],
		['active', false],
		['upcoming', false],
		['idle', false],
		['done', false],
		[undefined, false]
	] as const)('%s -> %s', (status, expected) => {
		expect(isActNow(status)).toBe(expected);
	});
});

test('page attrs', () => {
	expect(pageChromeAttrs({ actNowOpen: true })).toEqual({ 'data-act-now-open': 'true' });
	expect(pageChromeAttrs({ actNowOpen: false })).toEqual({ 'data-act-now-open': 'false' });
});

describe('data-fade (substep)', () => {
	const closed = { todo: 'none', active: 'none', upcoming: 'strong', idle: 'soft', done: 'soft' };
	test.each(statuses)('closed %s', (status) => {
		expect(nest({ status, open: false })['data-fade']).toBe(closed[status]);
	});
	test.each(statuses)('open %s never fades', (status) => {
		expect(nest({ status, open: true })['data-fade']).toBe('none');
	});
	test.each(statuses)('archive suppresses fade for closed %s', (status) => {
		expect(nest({ status, archive: true })['data-fade']).toBe('none');
	});
	test.each(statuses)('act-now open page takes over from the fade of closed %s', (status) => {
		const attrs = nest({ status, pageActNowOpen: true });
		expect(attrs['data-fade']).toBe('none');
		expect(attrs['data-header-dim']).toBe('true');
	});
	test.each(['step', 'row'] as const)('%s containers never fade', (kind) => {
		for (const status of statuses) {
			expect(nest({ nest: kind, status, open: false })['data-fade']).toBe('none');
		}
	});
	test('missing status does not fade', () => {
		expect(nest({ status: undefined })['data-fade']).toBe('none');
	});
});

describe('data-act-now', () => {
	test.each(statuses)('substep %s', (status) => {
		expect(nest({ status })['data-act-now']).toBe(status === 'todo' ? 'true' : 'false');
	});
	test('step/row never carry the act-now look', () => {
		expect(nest({ nest: 'step', status: 'todo' })['data-act-now']).toBe('false');
		expect(nest({ nest: 'row', status: 'todo' })['data-act-now']).toBe('false');
	});
});

describe('data-header-dim', () => {
	test('nothing dims without an act-now open page', () => {
		for (const kind of ['step', 'row', 'substep'] as const) {
			expect(nest({ nest: kind })['data-header-dim']).toBe('false');
		}
	});
	test('closed substep dims on an act-now open page', () => {
		expect(nest({ pageActNowOpen: true })['data-header-dim']).toBe('true');
	});
	test('open done substep keeps its header lit', () => {
		expect(nest({ pageActNowOpen: true, open: true, status: 'done' })['data-header-dim']).toBe(
			'false'
		);
	});
	test.each(['step', 'row'] as const)('%s ancestor stays lit, sibling dims', (kind) => {
		const page = { nest: kind, pageActNowOpen: true };
		expect(nest({ ...page, containsOpenActNow: true })['data-header-dim']).toBe('false');
		expect(nest({ ...page, containsOpenActNow: false })['data-header-dim']).toBe('true');
	});
	test.each(['step', 'row'] as const)('%s own open state does not exempt it', (kind) => {
		expect(nest({ nest: kind, pageActNowOpen: true, open: true })['data-header-dim']).toBe('true');
	});
});

test('stamps nest, status and state', () => {
	expect(nest({ nest: 'row', status: undefined, open: true })).toMatchObject({
		'data-nest': 'row',
		'data-status': undefined,
		'data-state': 'open'
	});
	expect(nest({ status: 'idle' })).toMatchObject({ 'data-status': 'idle', 'data-state': 'closed' });
});

import { describe, expect, test } from 'vitest';

import { appendStreamScope, orgFromPageSearch, streamScopeQuery } from './stream-scope.js';

describe('streamScopeQuery', () => {
	test('stream only', () => {
		expect(streamScopeQuery({ stream: 'pv-recovery' })).toBe('stream=pv-recovery');
	});

	test('stream + instance', () => {
		expect(streamScopeQuery({ stream: 'pv-recovery', instance: '261102-1' })).toBe(
			'stream=pv-recovery&instance=261102-1'
		);
	});

	test('stream + preview=1', () => {
		expect(streamScopeQuery({ stream: 'pv-recovery', preview: true })).toBe(
			'stream=pv-recovery&preview=1'
		);
	});

	test('stamps org when provided', () => {
		expect(streamScopeQuery({ stream: 'pv-recovery', preview: true, org: 'feragame' })).toBe(
			'stream=pv-recovery&preview=1&org=feragame'
		);
	});

	test('omits blank org', () => {
		expect(streamScopeQuery({ stream: 'pv-recovery', org: '  ' })).toBe('stream=pv-recovery');
	});
});

describe('orgFromPageSearch', () => {
	test('reads org from query string', () => {
		expect(orgFromPageSearch('?org=feragame&preview=1')).toBe('feragame');
		expect(orgFromPageSearch('org=feragame')).toBe('feragame');
	});

	test('reads org from URLSearchParams', () => {
		expect(orgFromPageSearch(new URLSearchParams('org=feragame'))).toBe('feragame');
	});

	test('absent or blank org → undefined', () => {
		expect(orgFromPageSearch('?stream=pv-recovery')).toBeUndefined();
		expect(orgFromPageSearch('?org=')).toBeUndefined();
		expect(orgFromPageSearch('?org=%20')).toBeUndefined();
	});
});

describe('appendStreamScope', () => {
	test('appends org onto existing params', () => {
		const params = appendStreamScope(new URLSearchParams({ jobId: 'intake' }), {
			stream: 'pv-recovery',
			org: 'feragame'
		});
		expect(params.get('jobId')).toBe('intake');
		expect(params.get('stream')).toBe('pv-recovery');
		expect(params.get('org')).toBe('feragame');
	});
});

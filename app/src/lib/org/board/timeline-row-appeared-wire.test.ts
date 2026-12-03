import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, test } from 'vitest';

const rowSrc = readFileSync(
	join(import.meta.dirname, '../timeline/timeline-row.svelte'),
	'utf8'
);
const cssSrc = readFileSync(
	join(import.meta.dirname, '../timeline/org-timeline.css'),
	'utf8'
);

describe('timeline-row just-appeared wire', () => {
	test('row stamps just-appeared attrs and clears via model', () => {
		expect(rowSrc).toContain('isRowJustAppeared');
		expect(rowSrc).toContain('clearRowAppeared');
		expect(rowSrc).toContain('data-just-appeared');
		expect(rowSrc).toContain('data-just-appeared-fade');
		expect(rowSrc).toContain('timeline-row-just-appeared');
		expect(rowSrc).toMatch(/FADE_MS\s*=\s*700/);
	});

	test('css ring uses --ring and --sse-appear-ring-ms', () => {
		expect(cssSrc).toContain('--sse-appear-ring-ms');
		expect(cssSrc).toContain(
			'.stream-timeline-row-accordion[data-just-appeared]'
		);
		expect(cssSrc).toContain(
			'.stream-timeline-row-accordion[data-just-appeared-fade]'
		);
		expect(cssSrc).toContain('var(--ring)');
	});
});

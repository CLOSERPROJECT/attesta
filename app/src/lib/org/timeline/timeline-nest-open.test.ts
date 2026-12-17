import { describe, expect, test } from 'vitest';
import { nestOpenForShowAll, nestOpenOnPaint } from './timeline-nest-open.js';

const honorDto = (expanded: boolean | undefined) => Boolean(expanded);
const previewForce = (_expanded: boolean | undefined) => true;

describe('nestOpenOnPaint', () => {
	test('first load: projected forMyRole under collapsed DTO nest opens (UAT step 1 = step 3)', () => {
		expect(
			nestOpenOnPaint({
				dtoExpanded: false,
				hasProjectedChildren: true,
				nestInitiallyOpen: honorDto
			})
		).toBe(true);
	});

	test('act-now DTO expanded opens even without projected children yet', () => {
		expect(
			nestOpenOnPaint({
				dtoExpanded: true,
				hasProjectedChildren: false,
				nestInitiallyOpen: honorDto
			})
		).toBe(true);
	});

	test('empty collapsed nest stays closed', () => {
		expect(
			nestOpenOnPaint({
				dtoExpanded: false,
				hasProjectedChildren: false,
				nestInitiallyOpen: honorDto
			})
		).toBe(false);
	});

	test('preview policy forces open regardless of DTO', () => {
		expect(
			nestOpenOnPaint({
				dtoExpanded: false,
				hasProjectedChildren: false,
				nestInitiallyOpen: previewForce
			})
		).toBe(true);
	});
});

describe('nestOpenForShowAll', () => {
	test('Show-all ON forces open from closed', () => {
		expect(nestOpenForShowAll(false, true)).toBe(true);
	});

	test('Show-all ON keeps already-open nests open', () => {
		expect(nestOpenForShowAll(true, true)).toBe(true);
	});

	test('Show-all OFF leaves nests sticky-open', () => {
		expect(nestOpenForShowAll(true, false)).toBe(true);
	});

	test('Show-all OFF leaves closed nests closed', () => {
		expect(nestOpenForShowAll(false, false)).toBe(false);
	});
});

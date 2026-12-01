import { describe, expect, test } from 'vitest';
import { createTranslate } from '@sjsf/form';
import { getSjsfTranslation } from './sjsf-translation.js';

describe('getSjsfTranslation', () => {
	test('English labels for stock chrome (baseLocale)', () => {
		const translate = createTranslate(getSjsfTranslation('en'));
		expect(translate('submit', {})).toBe('Submit');
		expect(translate('add-array-item', {})).toBe('Add item');
		expect(translate('remove-array-item', {})).toBe('Remove');
		expect(translate('yes', {})).toBe('Yes');
		expect(translate('no', {})).toBe('No');
		expect(translate('multi-schema-option-label', { index: 0 })).toBe('Option 1');
		expect(
			translate('validation-process-error', {
				error: { reason: 'aborted' } as never
			})
		).toBe('Validation aborted');
	});

	test('Italian labels when locale is it', () => {
		const translate = createTranslate(getSjsfTranslation('it'));
		expect(translate('submit', {})).toBe('Invia');
		expect(translate('add-array-item', {})).toBe('Aggiungi elemento');
		expect(translate('yes', {})).toBe('Sì');
	});

	test('falls back to upstream en for unknown-field-error', () => {
		const translate = createTranslate(getSjsfTranslation('en'));
		const msg = translate('unknown-field-error', { schema: { type: 'string' } });
		expect(msg).toContain('JSON Schema');
	});
});

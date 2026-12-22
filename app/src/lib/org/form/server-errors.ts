import type { Locale } from '#lib/paraglide/runtime.js';

import type { RefusalDetails } from '../commit-port.js';
import { refusalText } from '../refusal-text.js';
import { valueAt, wordSchemaErrors } from './ajv-form-validator.js';
import type { SubmitValidationError } from './submit-validation.js';

type Path = SubmitValidationError['path'];

/** Codes of `refusal.go` whose `field` is a property path of the form. */
const FIELD_CODES = new Set([
	'too-large',
	'wrong-type',
	'empty',
	'invalid-value',
	'reason-required',
	'file-required',
	'file-too-few',
	'file-too-many',
	'file-not-uploaded',
	'file-duplicate',
	'file-unavailable',
	'file-expired',
	'file-taken'
]);

/** The server gives the property names and, apart, the 1-based row in each list on the way. */
function formPath(field: readonly string[], row: readonly number[], value: unknown): Path {
	const path: Array<string | number> = [];
	const rows = [...row];
	let node = value;
	for (const [depth, name] of field.entries()) {
		path.push(name);
		node = valueAt(node, [name]);
		// A list at the end is the field itself, which may hold several files.
		if (depth < field.length - 1 && Array.isArray(node) && rows.length > 0) {
			const index = rows.shift()! - 1;
			path.push(index);
			node = node[index];
		}
	}
	return path;
}

/**
 * What a refused Commit says about single fields of the form, worded as the form words it.
 * `value` is the one that was sent.
 */
export function serverErrors(
	code: string,
	details: RefusalDetails,
	value: Record<string, unknown>,
	locale: Locale
): SubmitValidationError[] {
	if (code === 'schema') return wordSchemaErrors(details.fields ?? [], value, locale);
	const { field, row = [], id, link } = details;
	// A refused Passport input has a `field` too, which names an entity kind and not a place here.
	if (!FIELD_CODES.has(code) || !field?.length || id !== undefined || link !== undefined) return [];
	const { label: _label, row: _row, ...about } = details;
	return [{ path: formPath(field, row, value), message: refusalText(code, about) }];
}

export type HeldError = SubmitValidationError & { sent: string | undefined };

export function holdErrors(
	errors: readonly SubmitValidationError[],
	value: unknown
): readonly HeldError[] {
	return errors.map((error) => ({ ...error, sent: JSON.stringify(valueAt(value, error.path)) }));
}

/**
 * The form accepts what the server refused, so only an edit of that very value can tell that
 * the error may be gone.
 */
export function stillHeld(held: readonly HeldError[], value: unknown): readonly HeldError[] {
	return held.filter(({ path, sent }) => JSON.stringify(valueAt(value, path)) === sent);
}

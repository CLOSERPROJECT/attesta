import { createFormValidator, DEFAULT_AJV_CONFIG } from '@sjsf/ajv8-validator';
import type {
	FieldValueValidator,
	FormValueValidator,
	ValidationError,
	Validator,
	ValidatorFactoryOptions
} from '@sjsf/form';
import type { ErrorObject } from 'ajv';
import localizeEn from 'ajv-i18n/localize/en';
import localizeIt from 'ajv-i18n/localize/it';
import * as m from '#lib/paraglide/messages.js';
import { getLocale, type Locale } from '#lib/paraglide/runtime.js';

import type { SchemaRefusalField } from '../commit-port.js';
import { hasNothingToChoose } from '../refusal-text.js';

/** The server checks a Commit with the same rules; `form-schema-parity.test.ts` holds both to them. */
export const FORM_AJV_OPTIONS = { ...DEFAULT_AJV_CONFIG, $data: true, messages: false } as const;

/**
 * Draft validator: real Ajv (not noop) so JSON Schema `if`/`then` and
 * related keywords apply. `$data` is on for cheap cross-field rules later;
 * kernel seal Ajv lockstep stays out of this Attesta cut.
 *
 * `messages: false` + ajv-i18n so field/submit errors follow Paraglide locale
 * (English default; Italian when the locale cookie is `it`).
 *
 * No SPA cell-map strip — Draft validates as-is; Go prep owns Commit omit.
 */
export function createAjvFormValidator<T>(
	_options?: ValidatorFactoryOptions,
	locale: Locale = getLocale()
): Validator & FormValueValidator<T> & FieldValueValidator {
	const validator = createFormValidator<T>({
		ajvOptions: FORM_AJV_OPTIONS,
		localize: (errors) => localizeErrors(errors, locale)
	});
	return {
		...validator,
		validateFormValue(schema, value) {
			const result = validator.validateFormValue(schema, value);
			if (result.errors === undefined) return result;
			return { ...result, errors: finishErrors(result.errors, value, locale) };
		}
	};
}

function localizeErrors(errors: ErrorObject[], locale: Locale): ErrorObject[] {
	(locale === 'en' ? localizeEn : localizeIt)(errors);
	// Left empty here: the library puts the title in place of the property name wherever it
	// finds that name in the text, and a property can be called "field".
	for (const error of errors) if (asksForAnAnswer(error)) error.message = '';
	// `if` only repeats that its branch failed; the errors of the branch say why.
	return errors.filter(({ keyword }) => keyword !== 'if');
}

function finishErrors(
	errors: readonly ValidationError[],
	value: unknown,
	locale: Locale
): ValidationError[] {
	const required = m.form_required({}, { locale });
	const finished = errors.map(({ path, message }) => ({
		path: unansweredList(path, value) ?? path,
		message: message || required
	}));
	// Each blank entry of a list is an error, and now they all say the same about the list.
	const distinct = new Map(finished.map((error) => [JSON.stringify(error), error]));
	return [...distinct.values()];
}

/** The server's schema errors, which are in Ajv's words, as the form would show them. */
export function wordSchemaErrors(
	fields: readonly SchemaRefusalField[],
	value: unknown,
	locale: Locale
): ValidationError[] {
	const errors = fields.map(({ path, keyword, params }) => ({
		keyword,
		params: { ...params },
		data: valueAt(value, path),
		instancePath: '',
		schemaPath: '',
		at: path
	}));
	return finishErrors(
		localizeErrors(errors, locale).map((error) => {
			const { at, keyword, params, message = '' } = error as (typeof errors)[number] & ErrorObject;
			// Ajv does not say which property is one too many; the path does.
			const name = params.missingProperty ?? params.additionalProperty ?? params.propertyName;
			return {
				path: typeof name === 'string' ? [...at, name] : at,
				message: goneMessage({ keyword, params }, locale) ?? message
			};
		}),
		value,
		locale
	);
}

/**
 * The server holds the value to the form as it is now, and the open form accepted it: what it
 * offered has gone since, and Ajv's words for that ask for something the person cannot do.
 */
function goneMessage(
	error: { keyword: string; params: Record<string, unknown> },
	locale: Locale
): string | undefined {
	const { keyword } = error;
	if (hasNothingToChoose(error)) return m.form_nothing_to_choose({}, { locale });
	if (keyword === 'enum') return m.form_choice_gone({}, { locale });
	if (keyword === 'additionalProperties') return m.form_part_gone({}, { locale });
	return undefined;
}

/** Missing, or a list without the entries it needs: the same thing to the person. */
function asksForAnAnswer({ keyword, params, data }: ErrorObject): boolean {
	return (
		params.missingProperty !== undefined ||
		data === undefined ||
		data === null ||
		(keyword === 'minItems' && Array.isArray(data) && data.length === 0)
	);
}

type ErrorPath = ValidationError['path'];

export function valueAt(value: unknown, path: ErrorPath): unknown {
	return path.reduce<unknown>(
		(node, key) => (node as Record<string | number, unknown> | undefined)?.[key],
		value
	);
}

/**
 * A required list opens with blank entries. While all of them are blank the list itself has no
 * answer: a field that shows the list as a whole has no place for the errors of an entry.
 */
function unansweredList(path: ErrorPath, value: unknown): ErrorPath | undefined {
	if (typeof path.at(-1) !== 'number') return undefined;
	const listPath = path.slice(0, -1);
	const list = valueAt(value, listPath);
	const blank = Array.isArray(list) && list.every((entry) => entry === undefined || entry === null);
	return blank ? listPath : undefined;
}

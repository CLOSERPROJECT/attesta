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
	const localize = locale === 'en' ? localizeEn : localizeIt;
	const validator = createFormValidator<T>({
		ajvOptions: FORM_AJV_OPTIONS,
		localize: (errors) => {
			localize(errors);
			// Left empty here: the library puts the title in place of the property name wherever it
			// finds that name in the text, and a property can be called "field".
			for (const error of errors) if (asksForAnAnswer(error)) error.message = '';
			// `if` only repeats that its branch failed; the errors of the branch say why.
			return errors.filter(({ keyword }) => keyword !== 'if');
		}
	});
	const required = m.form_required({}, { locale });
	return {
		...validator,
		validateFormValue(schema, value) {
			const result = validator.validateFormValue(schema, value);
			if (result.errors === undefined) return result;
			const errors = result.errors.map(({ path, message }) => ({
				path: unansweredList(path, value) ?? path,
				message: message || required
			}));
			// Each blank entry of a list is an error, and now they all say the same about the list.
			const distinct = new Map(errors.map((error) => [JSON.stringify(error), error]));
			return { ...result, errors: [...distinct.values()] };
		}
	};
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

/**
 * A required list opens with blank entries. While all of them are blank the list itself has no
 * answer: a field that shows the list as a whole has no place for the errors of an entry.
 */
function unansweredList(path: ErrorPath, value: unknown): ErrorPath | undefined {
	if (typeof path.at(-1) !== 'number') return undefined;
	const listPath = path.slice(0, -1);
	const list = listPath.reduce<unknown>(
		(node, key) => (node as Record<string | number, unknown> | undefined)?.[key],
		value
	);
	const blank = Array.isArray(list) && list.every((entry) => entry === undefined || entry === null);
	return blank ? listPath : undefined;
}

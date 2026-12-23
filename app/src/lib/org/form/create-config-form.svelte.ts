import {
	createForm,
	type Config,
	type FormState,
	type Schema,
	type UiSchemaRoot,
	type ValidatorFactoryOptions
} from '@sjsf/form';
import { createFormIdBuilder } from '@sjsf/form/id-builders/modern';
import { createFormMerger } from '@sjsf/form/mergers/modern';
import { chain, fromFactories, fromRecord } from '@sjsf/form/lib/resolver';
import { resolver } from '@sjsf/form/resolvers/compat';
import { icons } from '@sjsf/lucide-icons';
import * as m from '#lib/paraglide/messages.js';
import { getLocale } from '#lib/paraglide/runtime.js';
import { ConfigForm, type ConfigFormDerivedEntry } from './config-form.svelte.js';
import { syncDeepLocalToDraft } from './deep-local-draft-sync.svelte.js';
import { theme } from './form-theme.js';
import { createAjvFormValidator } from './ajv-form-validator.js';
import { askRequiredChoices, isMultiChoice } from './required-choices.js';
import { getSjsfTranslation } from './sjsf-translation.js';
import { SubmitErrors } from './submit-errors.svelte.js';
import type { SubmitValidationError } from './submit-validation.js';
import {
	mergeSchemaDefaultsIntoFormData,
	resolveSchemaDateDefaultSentinels
} from './schema-defaults.js';

export type {
	ConfigForm,
	ConfigFormDerivedEntry,
	ConfigFormOptions
} from './config-form.svelte.js';

export type ConfigFormSchemas = {
	schema: Schema;
	uiSchema: UiSchemaRoot;
};

export type CreateConfigFormOptions<T extends Record<string, unknown> = Record<string, unknown>> = {
	uiSchema?: UiSchemaRoot;
	onSubmit?: (value: T) => void | Promise<void>;
	/** What a refused submit found wrong, and again as the person puts it right; empty at the end. */
	onSubmitErrors?: (errors: readonly SubmitValidationError[]) => void;
	/** When set, wraps sjsf `createForm` with ConfigForm derived + override policy. */
	derived?: Record<string, ConfigFormDerivedEntry>;
	/** See ConfigFormOptions.getDomain — `$domain` for derived exprs. */
	getDomain?: () => unknown;
	getCatalogs?: () => unknown;
	/** See ConfigFormOptions.getInstance — `$instance` for derived exprs. */
	getInstance?: () => unknown;
	/** Plant day from the bundle; undefined drops `$today` defaults. */
	getToday?: () => string | undefined;
	/**
	 * First sync tick — non-dirty bag populate (schema defaults / remount).
	 * Required so mount does not dirty via `setValue`.
	 */
	seedValue: (next: T) => void;
};

/**
 * Live-form value lives in deep `$state` so sjsf in-place mutations (array Add /
 * objectCtx.set) re-render. `syncDeepLocalToDraft` is the only Draft bridge —
 * first tick via `seedValue` (non-dirty), later edits via `setValue` (dirty).
 * DraftSession stays `$state.raw` + whole-object setValue for structuredClone persist.
 * Optional `derived` uses ConfigForm as the value owner (ADR-0016 override set).
 * derivedLeaf operator edits call ConfigForm.writePath / restore only — not sjsf
 * bindable assign — so override marking stays on one path.
 */
/** FormState plus optional ConfigForm when `options.derived` was passed. */
export type CreateConfigFormResult<T extends Record<string, unknown>> = FormState<T> & {
	configForm?: ConfigForm<T>;
	liveTaskForm?: import('./live-task-form.svelte.js').LiveTaskForm;
	/** Shows what the server refused in a value the form accepted. */
	showRefused?: (errors: readonly SubmitValidationError[]) => void;
	/** Stops the effects that follow the value (call from LiveTaskForm.dispose). */
	stopFollowing?: () => void;
};

/**
 * sjsf createForm reads `schema` / `uiSchema` reactively — pass a getter (or
 * object with getters) so plan/projection swaps update in place. Do not recreate
 * the form or `{#key}` remount (x0k anti-pattern: recreating form).
 */
export function createConfigForm<T extends Record<string, unknown>>(
	schemas: ConfigFormSchemas | (() => ConfigFormSchemas),
	getValue: () => T,
	setValue: (next: T) => void,
	options: CreateConfigFormOptions<T>
): CreateConfigFormResult<T> {
	const getSchemas = typeof schemas === 'function' ? schemas : () => schemas;
	// Cache by raw identity so getters stay stable across reads.
	let cachedRaw: Schema | undefined;
	let cachedUiRaw: UiSchemaRoot | undefined;
	let cachedToday: string | undefined;
	let cached: ConfigFormSchemas | undefined;
	const readSchemas = (): ConfigFormSchemas => {
		const raw = getSchemas();
		const uiRaw = options.uiSchema ?? raw.uiSchema;
		const today = options.getToday?.();
		if (raw.schema !== cachedRaw || uiRaw !== cachedUiRaw || today !== cachedToday) {
			cachedRaw = raw.schema;
			cachedUiRaw = uiRaw;
			cachedToday = today;
			// Resolve `$today` so sjsf re-merge/reset never injects the sentinel.
			cached = askRequiredChoices(resolveSchemaDateDefaultSentinels(raw.schema, today), uiRaw);
		}
		return cached!;
	};
	const readSchema = (): Schema => readSchemas().schema;
	const readUiSchema = (): UiSchemaRoot => readSchemas().uiSchema;
	// createForm skips merge when `value` is bound — seed defaults here (NIR +
	// resolved date). Merger preserves operator / partial drafts in formData.
	const seededValue = mergeSchemaDefaultsIntoFormData(
		readSchema(),
		getValue(),
		options.getToday?.()
	);
	const locale = getLocale();
	const translation = getSjsfTranslation(locale);
	const extraUiOptions = chain(
		// The label on screen points at a single control, and a group is none; the group also
		// overwrites aria-required with its own `required`.
		fromFactories({
			shadcn4RadioGroup: ({ title, required }: Config) => ({ 'aria-label': title, required }),
			shadcn4Field: ({ title, required, schema }: Config) =>
				isMultiChoice(schema)
					? { 'aria-label': required ? m.form_group_required({ title }, { locale }) : title }
					: {},
			// The browser holds the form until a required box is ticked, but "required" asks for an
			// answer: any one of several boxes, or an off. The validator checks that.
			shadcn4Checkboxes: () => ({ required: false }),
			shadcn4Checkbox: () => ({ required: false }),
			shadcn4Switch: () => ({ required: false })
		}),
		fromRecord({
			// Items of a fixed list carry their own titles; only the added rows are numbered.
			itemTitle: (title: string, index: number, fixed: number) =>
				index < fixed
					? title
					: m.form_array_item_title({ title, n: index - fixed + 1 }, { locale }),
			shadcn4ComboboxEmptyText: m.form_combobox_empty({}, { locale }),
			shadcn4DateRangePickerPlaceholder: m.form_date_range_placeholder({}, { locale })
		})
	);
	const validator = (factoryOptions?: ValidatorFactoryOptions) =>
		createAjvFormValidator<T>(factoryOptions, locale);
	const submitErrors = new SubmitErrors((errors) => options.onSubmitErrors?.(errors));

	if (options.derived !== undefined) {
		const engine = new ConfigForm<T>({
			schema: readSchema(),
			uiSchema: readUiSchema(),
			initialValue: seededValue,
			derived: options.derived,
			getDomain: options.getDomain,
			getCatalogs: options.getCatalogs,
			getInstance: options.getInstance,
			getToday: options.getToday
		});
		const [, setBound] = engine.valueBinding();
		const disposeLocalDraftSync = syncDeepLocalToDraft(
			() => engine.value as Record<string, unknown>,
			{
				seedDraft: (next) => options.seedValue(next as T),
				setDraft: (next) => setValue(next as T),
				isComputedValue: engine.isComputedValue
			}
		);
		const form = createForm<T>({
			theme,
			get schema() {
				return readSchema();
			},
			get uiSchema() {
				return readUiSchema();
			},
			resolver,
			translation,
			extraUiOptions,
			merger: createFormMerger,
			validator,
			idBuilder: createFormIdBuilder,
			icons,
			fieldsValidationDebounceMs: 0,
			value: [() => engine.value, (next) => setBound(next)],
			onSubmit: (value) => {
				submitErrors.set([]);
				void options.onSubmit?.(value);
			},
			onSubmitError: ({ errors }) => submitErrors.set(errors)
		}) as CreateConfigFormResult<T>;
		form.configForm = engine;
		form.showRefused = (errors) => submitErrors.refuse(form, errors, engine.value as T);
		const stopSubmitErrors = submitErrors.follow(form, () => engine.value);
		form.stopFollowing = () => {
			disposeLocalDraftSync();
			stopSubmitErrors();
		};
		return form;
	}

	let local = $state($state.snapshot(seededValue) as T);
	const disposeLocalDraftSync = syncDeepLocalToDraft(() => local as Record<string, unknown>, {
		seedDraft: (next) => options.seedValue(next as T),
		setDraft: (next) => setValue(next as T)
	});
	const form = createForm<T>({
		theme,
		get schema() {
			return readSchema();
		},
		get uiSchema() {
			return readUiSchema();
		},
		resolver,
		translation,
		extraUiOptions,
		merger: createFormMerger,
		validator,
		idBuilder: createFormIdBuilder,
		icons,
		fieldsValidationDebounceMs: 0,
		value: [
			() => local,
			(next) => {
				local = next;
			}
		],
		onSubmit: (value) => {
			submitErrors.set([]);
			void options.onSubmit?.(value);
		},
		onSubmitError: ({ errors }) => submitErrors.set(errors)
	}) as CreateConfigFormResult<T>;
	form.showRefused = (errors) => submitErrors.refuse(form, errors, local);
	const stopSubmitErrors = submitErrors.follow(form, () => local);
	form.stopFollowing = () => {
		disposeLocalDraftSync();
		stopSubmitErrors();
	};
	return form;
}

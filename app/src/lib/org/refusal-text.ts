import * as m from '#lib/paraglide/messages.js';

import type { RefusalDetails } from './commit-port.js';
import type { FileUploadError } from './file-upload-port.js';
import { formatFileSize } from './file-value.js';
import {
	acceptWords,
	tooLarge,
	type FileUploadOptions,
	type UploadFailure
} from './form/file-upload-model.js';

type Told = RefusalDetails & { roleName: (slug: string) => string };

type Upload = {
	name: string;
	size: number;
	/** The server's limit when it told one. */
	limit: number | undefined;
	/** How many files the server allows, when it told. */
	max: number;
	options: FileUploadOptions;
};

type Entry = {
	/** What a refused Commit says. */
	commit: (told: Told) => string;
	/** What a refused upload says, when more than that the server failed. */
	upload?: (file: Upload) => UploadFailure;
};

const final = (message: string): UploadFailure => ({ message, canRetry: false });
const again = (message: string): UploadFailure => ({ message, canRetry: true });

const general: Entry = { commit: () => m.refusal_general() };

const outdated: Entry = {
	commit: () => m.refusal_outdated(),
	upload: ({ name }) => final(m.file_error_form_outdated({ name }))
};

const connection: Entry = {
	commit: () => m.refusal_connection(),
	upload: ({ name }) => again(m.file_error_connection({ name }))
};

/** Names the field, or else the row, that the text is about. */
function at({ label, row, id }: Told, text: string): string {
	const named = label && row?.length ? m.refusal_row({ label, row: row.join('.') }) : label;
	const where = named || id;
	return where ? m.refusal_at({ where, text }) : text;
}

const onValue = (text: (told: Told) => string): Entry => ({
	commit: (told) => at(told, text(told))
});

// Keyed by the codes of `refusal.go`, and by the ones the ports make up for answers without one.
const REFUSALS: Record<string, Entry> = {
	'bad-request': general,
	'method-not-allowed': general,
	failed: general,
	'config-error': general,
	'record-missing': general,
	'file-not-allowed': general,
	'not-configured': {
		commit: general.commit,
		upload: ({ name }) => final(m.file_error_not_configured({ name }))
	},
	'request-too-large': { commit: () => m.commit_too_large() },
	interrupted: connection,
	connection,
	'signed-out': {
		commit: () => m.refusal_signed_out(),
		upload: ({ name }) => again(m.file_error_signed_out({ name }))
	},

	'stream-not-found': outdated,
	'instance-not-found': outdated,
	'task-not-found': outdated,
	'unknown-field': outdated,
	'wrong-instance': outdated,
	closed: { commit: () => m.refusal_closed(), upload: outdated.upload },

	forbidden: {
		commit: () => m.refusal_forbidden(),
		upload: ({ name }) => final(m.file_error_forbidden({ name }))
	},
	'role-not-allowed': {
		commit: ({ roles, roleName }) =>
			roles?.length
				? m.refusal_role_named({ roles: roles.map(roleName).join(', ') })
				: m.refusal_role()
	},
	'role-choice-needed': { commit: () => m.refusal_role_choice() },
	'task-done': { commit: () => m.refusal_task_done() },
	'job-not-started': { commit: () => m.refusal_job_not_started() },
	'not-ready': { commit: ({ detail }) => detail || m.refusal_not_ready() },
	'job-starts-once': { commit: () => m.refusal_job_starts_once() },
	'data-changed': { commit: () => m.refusal_data_changed() },
	'already-exists': {
		commit: ({ id }) => (id ? m.refusal_already_exists_id({ id }) : m.refusal_already_exists())
	},
	'passport-exists': { commit: () => m.refusal_passport_exists() },
	'passport-email': { commit: () => m.refusal_passport_email() },
	'passport-dots': { commit: () => m.refusal_passport_dots() },
	'config-rule': { commit: ({ detail }) => detail || m.refusal_general() },

	schema: {
		commit: ({ fields }) => {
			if (fields?.length && fields.every(hasNothingToChoose)) return m.refusal_schema_empty();
			return formChanged(fields) ? m.refusal_schema_changed() : m.refusal_schema();
		}
	},
	'invalid-value': onValue(() => m.refusal_invalid_value()),
	'nothing-to-submit': { commit: () => m.refusal_nothing_to_submit() },
	'unknown-row': { commit: () => m.refusal_unknown_row() },
	'reason-required': onValue(() => m.refusal_reason_required()),
	'rows-missing': {
		commit: ({ id }) => (id ? m.refusal_rows_missing_id({ id }) : m.refusal_rows_missing())
	},

	'too-large': {
		...onValue(({ maxBytes }) =>
			maxBytes
				? m.refusal_too_large_limit({ limit: formatFileSize(maxBytes) })
				: m.refusal_too_large()
		),
		upload: ({ name, size, limit }) =>
			// A proxy with a lower limit of its own does not tell it.
			final(
				limit && size > limit
					? tooLarge(name, size, limit)
					: m.file_error_too_large_unknown({ name })
			)
	},
	'wrong-type': {
		...onValue(() => m.refusal_wrong_type()),
		upload: ({ name, options }) =>
			final(m.file_error_wrong_type({ name, types: acceptWords(options.accept) }))
	},
	empty: {
		...onValue(() => m.refusal_empty()),
		upload: ({ name }) => final(m.file_error_empty({ name }))
	},
	'file-required': onValue(() => m.refusal_file_required()),
	'file-too-few': onValue(({ min = 1 }) => m.refusal_file_too_few({ min })),
	'file-too-many': onValue(({ max = 0 }) => m.refusal_file_too_many({ max })),
	'file-not-uploaded': onValue(() => m.refusal_file_not_uploaded()),
	'file-duplicate': onValue(() => m.refusal_file_duplicate()),
	'file-unavailable': onValue(() => m.refusal_file_unavailable()),
	'file-expired': onValue(() => m.refusal_file_expired()),
	'file-taken': onValue(() => m.refusal_file_taken()),
	'too-many-uploads': {
		commit: general.commit,
		upload: ({ name, max }) => again(m.file_error_too_many_unused({ name, max }))
	},

	'input-not-passport': onValue(({ link = '' }) => m.refusal_input_not_passport({ link })),
	'input-not-found': onValue(({ link = '' }) => m.refusal_input_not_found({ link })),
	'input-wrong-source': onValue(({ link = '' }) => m.refusal_input_wrong_source({ link })),
	'input-duplicate': onValue(({ link = '' }) => m.refusal_input_duplicate({ link })),
	'input-too-few': onValue(({ min = 1 }) => m.refusal_input_too_few({ min })),
	'input-too-many': onValue(({ max = 0 }) => m.refusal_input_too_many({ max })),
	'input-signature': onValue(({ link = '' }) => m.refusal_input_signature({ link }))
};

// The page shows something that is no longer so.
const OUT_OF_DATE = new Set([
	'stream-not-found',
	'instance-not-found',
	'task-not-found',
	'unknown-field',
	'wrong-instance',
	'closed',
	'task-done',
	'job-not-started',
	'not-ready',
	'job-starts-once',
	'data-changed',
	'passport-exists',
	'unknown-row',
	'record-missing',
	// The person's roles changed: the form is fetched again with the roles to offer.
	'role-choice-needed',
	'role-not-allowed'
]);

export function hasRefusalText(code: string): boolean {
	return Object.hasOwn(REFUSALS, code);
}

/**
 * What the open form offers or asks for is not what the server holds it to. The form asks for
 * every value it requires before sending, so a `required` one is for a row or field it lacks.
 */
const CHANGED_KEYWORDS = new Set(['enum', 'additionalProperties', 'required']);

const formChanged = (fields: RefusalDetails['fields']) =>
	Boolean(fields?.some((f) => CHANGED_KEYWORDS.has(f.keyword)));

/** An empty choice list: taken in the meantime, or never filled. The two look alike from here. */
export function hasNothingToChoose({
	keyword,
	params
}: {
	keyword: string;
	params: Record<string, unknown>;
}): boolean {
	const { allowedValues } = params;
	return keyword === 'enum' && Array.isArray(allowedValues) && allowedValues.length === 0;
}

export function isPageOutOfDate(code: string, { fields }: RefusalDetails = {}): boolean {
	return OUT_OF_DATE.has(code) || formChanged(fields);
}

function entry(code: string): Entry {
	return hasRefusalText(code) ? REFUSALS[code] : general;
}

/** `roleName` turns a role slug into its name; slugs are shown where it knows none. */
export function refusalText(
	code: string,
	details: RefusalDetails = {},
	roleName: (slug: string) => string = (slug) => slug
): string {
	return entry(code).commit({ ...details, roleName });
}

export function uploadFailure(
	error: Pick<FileUploadError, 'code' | 'maxBytes' | 'max'>,
	options: FileUploadOptions,
	file: Pick<File, 'name' | 'size'>
): UploadFailure {
	const { name, size } = file;
	const limit = error.maxBytes ?? options.maxBytes;
	return (
		entry(error.code).upload?.({ name, size, limit, max: error.max ?? 0, options }) ??
		again(m.file_error_failed({ name }))
	);
}

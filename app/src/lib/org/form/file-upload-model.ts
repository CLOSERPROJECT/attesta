import * as m from '#lib/paraglide/messages.js';
import { getLocale } from '#lib/paraglide/runtime.js';

import type { FileUploadError } from '../file-upload-port.js';
import { formatFileSize } from '../file-value.js';

/** `ui:options.fileUpload`, projected by Go from the Config. */
export type FileUploadOptions = {
	field: string;
	many: boolean;
	accept: string[];
	max?: number;
	/** Absent when the server told no limit, as in a boot preview. */
	maxBytes?: number;
};

export function parseFileUploadOptions(raw: unknown): FileUploadOptions | null {
	if (raw === null || typeof raw !== 'object') return null;
	const { field, many, accept, max, maxBytes } = raw as Record<string, unknown>;
	if (typeof field !== 'string' || field === '') return null;
	const positive = (n: unknown) => (typeof n === 'number' && n > 0 ? n : undefined);
	return {
		field,
		many: many === true,
		accept: Array.isArray(accept) ? accept.filter((a): a is string => typeof a === 'string') : [],
		max: many === true ? positive(max) : 1,
		maxBytes: positive(maxBytes)
	};
}

const TYPE_WORDS: Record<string, () => string> = {
	'image/*': () => m.file_type_images(),
	'video/*': () => m.file_type_video(),
	'audio/*': () => m.file_type_audio(),
	'text/plain': () => m.file_type_text(),
	'text/*': () => m.file_type_text(),
	'image/heic': () => 'HEIC',
	'image/heif': () => 'HEIC',
	'image/svg+xml': () => 'SVG',
	'image/webp': () => 'WebP',
	'application/msword': () => 'Word',
	'application/vnd.openxmlformats-officedocument.wordprocessingml.document': () => 'Word',
	'application/vnd.ms-excel': () => 'Excel',
	'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet': () => 'Excel',
	'application/vnd.ms-powerpoint': () => 'PowerPoint',
	'application/vnd.openxmlformats-officedocument.presentationml.presentation': () => 'PowerPoint',
	'application/vnd.oasis.opendocument.text': () => 'OpenDocument',
	'application/vnd.oasis.opendocument.spreadsheet': () => 'OpenDocument',
	'application/vnd.oasis.opendocument.presentation': () => 'OpenDocument'
};

export function acceptWords(accept: readonly string[]): string {
	if (accept.length === 0) return m.file_type_any();
	const words = accept.map(
		(type) => TYPE_WORDS[type]?.() ?? type.slice(type.indexOf('/') + 1).toUpperCase()
	);
	return new Intl.ListFormat(getLocale(), { type: 'conjunction' }).format(new Set(words));
}

export function uploadHelp(options: FileUploadOptions): string {
	const words = acceptWords(options.accept);
	const types = words.charAt(0).toLocaleUpperCase(getLocale()) + words.slice(1);
	const parts = [`${types}.`];
	if (options.maxBytes) {
		const input = { types, size: formatFileSize(options.maxBytes) };
		parts[0] = options.many ? m.file_help_many(input) : m.file_help(input);
	}
	if (options.many && options.max) parts.push(m.file_help_max({ max: options.max }));
	return parts.join(' ');
}

export function acceptsImages(accept: readonly string[]): boolean {
	return accept.length === 0 || accept.some((type) => type.startsWith('image/'));
}

/**
 * Browsers take the type from the file name, and name office, text and archive types in their
 * own ways. Only these are the same everywhere; the server decides about the rest.
 */
function browserIsSure(type: string): boolean {
	return /^(image|video|audio)\//.test(type) || type === 'application/pdf';
}

function accepts(accept: readonly string[], type: string): boolean {
	return (
		accept.length === 0 ||
		accept.includes(type) ||
		accept.includes(`${type.slice(0, type.indexOf('/'))}/*`)
	);
}

/** Why the file cannot be sent, or null. */
export function refuseBeforeSending(
	options: FileUploadOptions,
	file: Pick<File, 'name' | 'size' | 'type'>
): string | null {
	const { name, size } = file;
	if (size === 0) return m.file_error_empty({ name });
	if (options.maxBytes && size > options.maxBytes) {
		return tooLarge(name, size, options.maxBytes);
	}
	if (browserIsSure(file.type) && !accepts(options.accept, file.type)) {
		return m.file_error_wrong_type({ name, types: acceptWords(options.accept) });
	}
	return null;
}

function tooLarge(name: string, size: number, limit: number): string {
	return m.file_error_too_large({
		name,
		size: formatFileSize(size, { round: 'up' }),
		limit: formatFileSize(limit)
	});
}

export type UploadFailure = {
	message: string;
	/** Sending the same file again can work. */
	canRetry: boolean;
};

export function uploadFailure(
	error: Pick<FileUploadError, 'code' | 'maxBytes'>,
	options: FileUploadOptions,
	file: Pick<File, 'name' | 'size'>
): UploadFailure {
	const { name } = file;
	const final = (message: string) => ({ message, canRetry: false });
	const again = (message: string) => ({ message, canRetry: true });
	switch (error.code) {
		case 'connection':
		case 'interrupted':
			return again(m.file_error_connection({ name }));
		case 'signed-out':
			return again(m.file_error_signed_out({ name }));
		case 'too-large': {
			const limit = error.maxBytes ?? options.maxBytes;
			// A proxy with a lower limit of its own does not tell it.
			return final(
				limit && file.size > limit
					? tooLarge(name, file.size, limit)
					: m.file_error_too_large_unknown({ name })
			);
		}
		case 'wrong-type':
			return final(m.file_error_wrong_type({ name, types: acceptWords(options.accept) }));
		case 'empty':
			return final(m.file_error_empty({ name }));
		case 'forbidden':
			return final(m.file_error_forbidden({ name }));
		case 'not-configured':
			return final(m.file_error_not_configured({ name }));
		case 'unknown-field':
		case 'stream-not-found':
		case 'task-not-found':
		case 'instance-not-found':
		case 'wrong-instance':
		case 'closed':
			return final(m.file_error_form_outdated({ name }));
		default:
			return again(m.file_error_failed({ name }));
	}
}

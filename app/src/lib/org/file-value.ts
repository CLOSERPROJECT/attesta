import { getLocale } from '#lib/paraglide/runtime.js';

/** A stored file as it stands in a Draft, a Submission or an entity (ADR-0027). */
export type FileValue = {
	fileId: string;
	name: string;
	type: string;
	size: number;
	sha256: string;
};

export function isFileValue(value: unknown): value is FileValue {
	if (value === null || typeof value !== 'object') return false;
	const { fileId, name } = value as Record<string, unknown>;
	return typeof fileId === 'string' && fileId !== '' && typeof name === 'string';
}

/** Takes one file or a list: a transform may unwrap a list that holds a single file. */
export function filesIn(value: unknown): FileValue[] {
	return (Array.isArray(value) ? value : [value]).filter(isFileValue);
}

const KB = 1024;
const MB = KB * KB;

/** `round: 'up'` keeps a file just over a limit from reading as the limit itself. */
export function formatFileSize(
	bytes: number,
	options: { locale?: string; round?: 'nearest' | 'up' } = {}
): string {
	const inMB = bytes >= MB;
	const scaled = inMB ? (bytes / MB) * 10 : bytes / KB;
	const whole = Math.max(1, options.round === 'up' ? Math.ceil(scaled) : Math.round(scaled));
	const number = new Intl.NumberFormat(options.locale ?? getLocale()).format(
		inMB ? whole / 10 : whole
	);
	return `${number} ${inMB ? 'MB' : 'KB'}`;
}

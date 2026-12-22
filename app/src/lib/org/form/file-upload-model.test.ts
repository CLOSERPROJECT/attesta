import { beforeEach, describe, expect, test } from 'vitest';

import { overwriteGetLocale } from '#lib/paraglide/runtime.js';

import {
	acceptWords,
	acceptsImages,
	parseFileUploadOptions,
	refuseBeforeSending,
	uploadHelp,
	type FileUploadOptions
} from './file-upload-model.js';
import { uploadFailure } from '../refusal-text.js';

const MB = 1024 * 1024;
const photo: FileUploadOptions = {
	field: 'photo',
	many: false,
	accept: ['image/*', 'application/pdf'],
	max: 1,
	maxBytes: 25 * MB
};

beforeEach(() => overwriteGetLocale(() => 'en'));

describe('options from the bundle', () => {
	test('a list keeps its limit, a single field holds one', () => {
		expect(parseFileUploadOptions({ field: 'reports', many: true, max: 5, maxBytes: 9 })).toEqual({
			field: 'reports',
			many: true,
			accept: [],
			max: 5,
			maxBytes: 9
		});
		expect(parseFileUploadOptions({ field: 'photo', many: false })?.max).toBe(1);
		expect(parseFileUploadOptions(undefined)).toBeNull();
		expect(parseFileUploadOptions({})).toBeNull();
	});
});

describe('help', () => {
	test('says types and size in words', () => {
		expect(uploadHelp(photo)).toBe('Images and PDF, up to 25 MB.');
		expect(uploadHelp({ ...photo, many: true, max: 3 })).toBe(
			'Images and PDF, up to 25 MB each. Files: 3 at most.'
		);
		expect(uploadHelp({ field: 'x', many: false, accept: [] })).toBe('Any type of file.');
		overwriteGetLocale(() => 'it');
		expect(uploadHelp(photo)).toBe('Immagini e PDF, fino a 25 MB.');
	});

	test('names each type once', () => {
		expect(acceptWords(['image/heic', 'image/heif', 'image/jpeg', 'text/csv'])).toBe(
			'HEIC, JPEG, and CSV'
		);
	});

	test('offers the camera only where a photo is accepted', () => {
		expect(acceptsImages([])).toBe(true);
		expect(acceptsImages(['application/pdf', 'image/png'])).toBe(true);
		expect(acceptsImages(['application/pdf'])).toBe(false);
	});
});

describe('checks before sending', () => {
	const refuse = (file: Partial<File>) =>
		refuseBeforeSending(photo, { name: 'a', size: 10, type: '', ...file });

	test('refuses what cannot be accepted, naming the file', () => {
		expect(refuse({ name: 'big.jpg', size: 25 * MB + 1 })).toBe(
			'big.jpg is 25.1 MB. The limit is 25 MB.'
		);
		expect(refuse({ name: 'v.mp4', type: 'video/mp4' })).toBe(
			'v.mp4 is not a type of file accepted here. Accepted: images and PDF.'
		);
		expect(refuse({ name: 'zero.jpg', size: 0 })).toBe('zero.jpg is empty.');
	});

	test('leaves the rest to the server', () => {
		for (const type of ['', 'application/octet-stream', 'application/vnd.ms-excel', 'image/heic']) {
			expect(refuse({ type })).toBeNull();
		}
		expect(refuse({ size: 25 * MB })).toBeNull();
	});
});

describe('server answers', () => {
	const file = { name: 'a.jpg', size: 30 * MB };
	const codes = [
		'bad-request unknown-field empty interrupted forbidden stream-not-found task-not-found',
		'instance-not-found wrong-instance closed too-large wrong-type failed not-configured',
		'connection signed-out too-many-uploads'
	]
		.join(' ')
		.split(' ');

	test.each(['en', 'it'] as const)('every one has a message with the file name (%s)', (locale) => {
		overwriteGetLocale(() => locale);
		for (const code of codes) {
			expect(uploadFailure({ code }, photo, file).message, code).toContain('a.jpg');
		}
	});

	test('a retry is offered only where it can help', () => {
		const retried = codes.filter((code) => uploadFailure({ code }, photo, file).canRetry);
		expect(retried).toEqual([
			'bad-request',
			'interrupted',
			'failed',
			'connection',
			'signed-out',
			'too-many-uploads'
		]);
	});

	test('too many unused files says how many and what to do', () => {
		const refused = { code: 'too-many-uploads', max: 100 };
		expect(uploadFailure(refused, photo, file).message).toMatch(/100 files.*Submit.*4 days/);
		overwriteGetLocale(() => 'it');
		expect(uploadFailure(refused, photo, file).message).toMatch(/100 file.*Invia.*4 giorni/);
	});

	test('the limit is the one the server told', () => {
		expect(uploadFailure({ code: 'too-large', maxBytes: 5 * MB }, photo, file).message).toBe(
			'a.jpg is 30 MB. The limit is 5 MB.'
		);
		const small = { name: 'a.jpg', size: MB };
		expect(uploadFailure({ code: 'too-large' }, photo, small).message).toBe('a.jpg is too large.');
	});
});

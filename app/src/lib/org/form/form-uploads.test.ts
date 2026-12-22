import { beforeEach, describe, expect, test, vi } from 'vitest';

import { overwriteGetLocale } from '#lib/paraglide/runtime.js';

import {
	FileUploadError,
	type FileUploadOptions as SendOptions,
	type FileUploadPort,
	type FileUploadTarget
} from '../file-upload-port.js';
import type { FileValue } from '../file-value.js';
import type { FileUploadOptions } from './file-upload-model.js';
import { FormUploads, type ParkedUpload } from './form-uploads.svelte.js';

const stored = (fileId: string): FileValue => ({
	fileId,
	name: fileId,
	type: '',
	size: 1,
	sha256: ''
});
const picked = (name: string, bytes = 'x') => new File([bytes], name, { type: 'image/jpeg' });
const settled = () => new Promise((resolve) => setTimeout(resolve));

type Sent = {
	target: FileUploadTarget;
	file: File;
	options: SendOptions;
	done: (value: FileValue) => void;
	fail: (error: Error) => void;
};

function form(options: Partial<FileUploadOptions> = {}, parked: ParkedUpload[] = []) {
	const sent: Sent[] = [];
	const port: FileUploadPort = {
		upload: (target, file, sendOptions) =>
			new Promise((done, fail) => sent.push({ target, file, options: sendOptions, done, fail }))
	};
	const value: FileValue[] = [];
	const onStart = vi.fn();
	const uploads = new FormUploads({
		port: () => port,
		target: () => ({ stream: 's', instance: 'i', jobId: 'j', taskId: 't', jobInstanceId: 'i' }),
		onStart,
		parked
	});
	const open = (path = '["reports"]') =>
		uploads.open(path, {
			options: () => ({
				field: 'reports',
				many: true,
				accept: ['image/*'],
				maxBytes: 5,
				...options
			}),
			held: () => value.length,
			onUploaded: (file) => value.push(file)
		});
	return { uploads, open, field: open(), sent, value, onStart };
}

beforeEach(() => overwriteGetLocale(() => 'en'));

describe('uploads of a form', () => {
	test('each file goes on its own and joins the value when it arrived', async () => {
		const { uploads, field, sent, value, onStart } = form();
		field.choose([picked('a.jpg'), picked('b.jpg')]);
		expect(sent.map((s) => [s.target.field, s.file.name])).toEqual([
			['reports', 'a.jpg'],
			['reports', 'b.jpg']
		]);
		expect(onStart).toHaveBeenCalled();
		expect(uploads.running).toBe(true);
		sent[1].options.onProgress(0.5);
		expect(field.rows.map((row) => row.progress)).toEqual([0, 0.5]);

		sent[1].done(stored('b'));
		await settled();
		expect(value).toEqual([stored('b')]);
		expect(field.rows.map((row) => row.file.name)).toEqual(['a.jpg']);
		expect(field.said).toBe('b.jpg uploaded');
		expect(uploads.running).toBe(true);
	});

	test('a failed one stays visible, holds nothing up and can be sent again', async () => {
		const { uploads, field, sent, value } = form();
		field.choose([picked('a.jpg')]);
		sent[0].fail(new FileUploadError('connection'));
		await settled();
		expect(uploads.running).toBe(false);
		expect(field.rows[0].failure?.canRetry).toBe(true);
		expect(field.said).toBe(field.rows[0].failure?.message);

		field.retry(field.rows[0].id);
		expect(uploads.running).toBe(true);
		sent[1].done(stored('a'));
		await settled();
		expect([value.length, field.rows.length]).toEqual([1, 0]);
	});

	test('what the checks refuse is shown and never sent', () => {
		const { uploads, field, sent, onStart } = form();
		field.choose([picked('big.jpg', '123456')]);
		expect(field.rows[0].failure).toMatchObject({ canRetry: false });
		expect([sent.length, uploads.running]).toEqual([0, false]);
		expect(onStart).not.toHaveBeenCalled();
	});

	test('an answer after a cancel changes nothing', async () => {
		const { field, sent, value } = form();
		field.choose([picked('a.jpg')]);
		field.drop(field.rows[0].id);
		expect(sent[0].options.signal.aborted).toBe(true);
		expect(field.said).toBe('Upload of a.jpg cancelled');
		sent[0].done(stored('a'));
		await settled();
		expect([value, field.rows]).toEqual([[], []]);
	});

	test('a full list names the files left out; refused files take no room', () => {
		const { field, sent, value } = form({ max: 2 });
		value.push(stored('old'));
		field.choose([picked('big.jpg', '123456'), picked('b.jpg'), picked('c.jpg'), picked('d.jpg')]);
		expect(sent.map((s) => s.file.name)).toEqual(['b.jpg']);
		expect(field.full).toBe(true);
		expect(field.leftOut).toBe('Files: 2 at most. Not added: c.jpg, d.jpg.');
	});

	test('a retry finds no room in a list that filled up', async () => {
		const { field, sent, value } = form({ max: 1 });
		field.choose([picked('a.jpg')]);
		sent[0].fail(new FileUploadError('failed'));
		await settled();
		value.push(stored('other'));
		field.retry(field.rows[0].id);
		expect(sent).toHaveLength(1);
		expect(field.leftOut).toContain('a.jpg');
	});

	test('a field for one file follows the last choice', async () => {
		const { field, sent, value } = form({ many: false });
		field.choose([picked('a.jpg')]);
		field.choose([picked('b.jpg')]);
		expect(sent[0].options.signal.aborted).toBe(true);
		sent[0].done(stored('a'));
		sent[1].done(stored('b'));
		await settled();
		expect(value).toEqual([stored('b')]);
	});

	test('removing the list row of a field cancels its uploads only', async () => {
		const { uploads, open, field, sent } = form();
		const other = open('["panels",1,"photo"]');
		field.choose([picked('a.jpg')]);
		other.choose([picked('b.jpg')]);
		other.leave();
		await settled();
		expect(sent.map((s) => s.options.signal.aborted)).toEqual([false, true]);
		expect(uploads.running).toBe(true);
		expect(uploads.close().map((p) => p.file.name)).toEqual(['a.jpg']);
	});
});

describe('closing a form', () => {
	test('stops what runs and shows it again, with a retry, when reopened', async () => {
		const first = form();
		first.field.choose([picked('a.jpg'), picked('big.jpg', '123456')]);
		first.field.path = '["panels",0,"photo"]';
		first.field.leave();
		const parked = first.uploads.close();
		expect(first.sent[0].options.signal.aborted).toBe(true);
		first.sent[0].done(stored('late'));
		await settled();
		expect(first.value).toEqual([]);

		const again = form({}, parked);
		expect(again.field.rows).toEqual([]);
		const field = again.open('["panels",0,"photo"]');
		expect(field.rows.map((row) => row.failure)).toEqual([
			{ message: 'The form was closed before a.jpg was uploaded. Try again.', canRetry: true },
			{ message: 'big.jpg is 1 KB. The limit is 1 KB.', canRetry: false }
		]);
		field.retry(field.rows[0].id);
		expect(again.sent[0].file.name).toBe('a.jpg');
	});

	test('starting over forgets everything', () => {
		const { uploads, field, sent } = form({}, [
			{ path: '["x"]', file: picked('p.jpg'), failure: { message: '', canRetry: true } }
		]);
		field.choose([picked('a.jpg')]);
		uploads.discard();
		expect(sent[0].options.signal.aborted).toBe(true);
		expect([field.rows, uploads.close()]).toEqual([[], []]);
	});
});

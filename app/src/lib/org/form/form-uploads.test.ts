import { beforeEach, describe, expect, test, vi } from 'vitest';

import { overwriteGetLocale } from '#lib/paraglide/runtime.js';

import {
	FileUploadError,
	type FileSendOptions,
	type FileUploadPort,
	type FileUploadTarget
} from '../file-upload-port.js';
import type { FileValue } from '../file-value.js';
import type { FileUploadOptions } from './file-upload-model.js';
import { FormUploads } from './form-uploads.svelte.js';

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
	options: FileSendOptions;
	done: (value: FileValue) => void;
	fail: (error: Error) => void;
};

/** `uploads` of another form: this one shows the same Draft. */
function form(options: Partial<FileUploadOptions> = {}, uploads = new FormUploads()) {
	const sent: Sent[] = [];
	const port: FileUploadPort = {
		upload: (target, file, sendOptions) =>
			new Promise((done, fail) => sent.push({ target, file, options: sendOptions, done, fail }))
	};
	const value: FileValue[] = [];
	const onStart = vi.fn();
	const onClosed = vi.fn();
	uploads.join({
		port: () => port,
		target: () => ({ stream: 's', instance: 'i', jobId: 'j', taskId: 't', jobInstanceId: 'i' }),
		onStart
	});
	const open = (path = '["reports"]') =>
		uploads.openField(path, {
			options: () => ({
				field: 'reports',
				many: true,
				accept: ['image/*'],
				maxBytes: 5,
				...options
			}),
			held: () => value.length,
			onUploaded: (file, inOrder) => value.splice(0, Infinity, ...inOrder([...value, file]))
		});
	const field = open();
	const close = () => {
		field.leave();
		uploads.leave(onClosed);
	};
	return { uploads, open, field, close, sent, value, onStart, onClosed };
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

	test('a list keeps the order of choice, whatever arrives first', async () => {
		const { field, sent, value } = form();
		value.push(stored('before'));
		field.choose(['a', 'b', 'c'].map((name) => picked(name)));
		sent[0].fail(new FileUploadError('failed'));
		for (const at of [2, 1]) sent[at].done(stored(sent[at].file.name));
		await settled();
		field.retry(field.rows[0]);
		sent[3].done(stored('a'));
		await settled();
		expect(value.map(({ fileId }) => fileId)).toEqual(['before', 'a', 'b', 'c']);
	});

	test('three run at once in a form; the others wait and can be cancelled', async () => {
		const { uploads, open, field, sent, onStart } = form();
		const other = open('["photo"]');
		const names = () => sent.map((s) => s.file.name);
		field.choose(['a', 'b', 'c', 'd'].map((name) => picked(name)));
		other.choose([picked('e'), picked('f')]);
		expect(names()).toEqual(['a', 'b', 'c']);
		expect(field.rows.map((row) => row.waiting)).toEqual([false, false, false, true]);
		expect(other.said).toBe('f is waiting to upload');
		expect(onStart).toHaveBeenCalledTimes(6);

		field.drop(field.rows[3]);
		sent[0].done(stored('a'));
		await settled();
		expect(names()).toEqual(['a', 'b', 'c', 'e']);
		sent[1].fail(new FileUploadError('failed'));
		await settled();
		expect(names()).toEqual(['a', 'b', 'c', 'e', 'f']);

		field.drop(field.rows[1]);
		field.drop(field.rows[0]);
		field.choose([picked('g'), picked('h')]);
		other.drop(other.rows[0]);
		expect(names()).toEqual(['a', 'b', 'c', 'e', 'f', 'g', 'h']);
		expect(uploads.running).toBe(true);
	});

	test('a failed one stays visible and can be sent again', async () => {
		const { uploads, field, sent, value } = form();
		field.choose([picked('a.jpg')]);
		sent[0].fail(new FileUploadError('connection'));
		await settled();
		expect(uploads.running).toBe(false);
		expect(field.rows[0].failure?.canRetry).toBe(true);
		expect(field.said).toBe(field.rows[0].failure?.message);

		field.retry(field.rows[0]);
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

	test('every file shown must be stored or removed before the form is sent', async () => {
		const { uploads, field, sent } = form();
		expect(uploads.submitHold).toBeNull();
		field.choose([picked('a.jpg'), picked('big.jpg', '123456')]);
		expect(uploads.submitHold).toBe('Wait for the upload to finish, then submit the form.');
		sent[0].fail(new FileUploadError('connection'));
		await settled();
		expect(uploads.submitHold).toBe(
			'Not uploaded: a.jpg, big.jpg. Try again or remove these files, then submit the form.'
		);
		field.drop(field.rows[1]);
		field.retry(field.rows[0]);
		sent[1].done(stored('a'));
		await settled();
		expect(uploads.submitHold).toBeNull();
	});

	test('an answer after a cancel changes nothing', async () => {
		const { field, sent, value } = form();
		field.choose([picked('a.jpg')]);
		field.drop(field.rows[0]);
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
		field.retry(field.rows[0]);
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
		expect(field.rows.map((row) => row.file.name)).toEqual(['a.jpg']);
		field.drop(field.rows[0]);
		expect(uploads.empty).toBe(true);
	});
});

describe('closing a form', () => {
	test('stops what runs and shows it again, with a retry, when reopened', async () => {
		const first = form();
		first.field.choose([picked('a.jpg'), picked('big.jpg', '123456')]);
		first.field.path = '["panels",0,"photo"]';
		first.close();
		await settled();
		expect(first.sent[0].options.signal.aborted).toBe(true);
		expect(first.onClosed).toHaveBeenCalledOnce();
		expect(first.uploads.running).toBe(false);
		first.sent[0].done(stored('late'));
		await settled();
		expect(first.value).toEqual([]);

		const again = form({}, first.uploads);
		expect(again.field.rows).toEqual([]);
		const field = again.open('["panels",0,"photo"]');
		expect(field.rows.map((row) => row.failure)).toEqual([
			{ message: 'The form was closed before a.jpg was uploaded. Try again.', canRetry: true },
			{ message: 'big.jpg is 1 KB. The limit is 1 KB.', canRetry: false }
		]);
		field.retry(field.rows[0]);
		expect(again.sent[0].file.name).toBe('a.jpg');
	});

	test('sends none of those that wait, and shows them again too', async () => {
		const first = form();
		first.field.choose(['a', 'b', 'c', 'd'].map((name) => picked(name)));
		first.close();
		await settled();
		expect(first.sent.map((s) => [s.file.name, s.options.signal.aborted])).toEqual([
			['a', true],
			['b', true],
			['c', true]
		]);
		const { field } = form({}, first.uploads);
		expect(field.rows.map((row) => row.failure?.canRetry)).toEqual([true, true, true, true]);
	});

	test('starting over forgets everything', () => {
		const { uploads, field, sent } = form();
		field.choose([picked('a.jpg'), picked('big.jpg', '123456')]);
		uploads.discard();
		expect(sent[0].options.signal.aborted).toBe(true);
		expect([field.rows, uploads.empty]).toEqual([[], true]);
	});
});

describe('another form over the same Draft', () => {
	const replace = {
		'opens before the old one closes': (old: ReturnType<typeof form>) => {
			const next = form({}, old.uploads);
			old.close();
			return next;
		},
		'opens after the old one closed': (old: ReturnType<typeof form>) => {
			old.close();
			return form({}, old.uploads);
		}
	};

	test.each(Object.entries(replace))('keeps the uploads when it %s', async (_, swap) => {
		const old = form();
		old.field.choose([picked('a.jpg'), picked('big.jpg', '123456')]);
		const next = swap(old);
		await settled();
		expect(old.sent[0].options.signal.aborted).toBe(false);
		expect(old.onClosed).not.toHaveBeenCalled();
		expect(next.field.rows.map((row) => row.file.name)).toEqual(['a.jpg', 'big.jpg']);
		old.sent[0].options.onProgress(0.5);
		expect(next.field.rows[0].progress).toBe(0.5);

		old.sent[0].done(stored('a'));
		await settled();
		expect([old.value, next.value]).toEqual([[], [stored('a')]]);
		expect(next.field.said).toBe('a.jpg uploaded');

		next.close();
		await settled();
		expect(next.onClosed).toHaveBeenCalledOnce();
	});

	test('a file that arrives while its field is not shown can be sent again', async () => {
		const old = form();
		const hidden = old.open('["plan"]');
		hidden.choose([picked('a.jpg')]);
		const next = form({}, old.uploads);
		hidden.leave();
		old.close();
		old.sent[0].done(stored('a'));
		await settled();
		expect(next.uploads.running).toBe(false);
		expect(next.open('["plan"]').rows[0].failure?.canRetry).toBe(true);
	});
});

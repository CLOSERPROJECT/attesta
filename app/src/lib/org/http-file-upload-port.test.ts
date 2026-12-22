import { describe, expect, test, vi } from 'vitest';

import type { FileUploadError } from './file-upload-port.js';
import { createHttpFileUploadPort } from './http-file-upload-port.js';

const target = {
	stream: 'file-fields',
	instance: 'J-1',
	jobId: 'job',
	taskId: 'inspect',
	jobInstanceId: 'J-1',
	field: 'panels[].reports'
};
const stored = { fileId: 'f1', name: 'a.pdf', type: 'application/pdf', size: 3, sha256: 'ab' };
const file = new File(['abc'], 'a.pdf', { type: 'application/pdf' });

class FakeRequest {
	upload: { onprogress?: (event: Partial<ProgressEvent>) => void } = {};
	onload?: () => void;
	onerror?: () => void;
	onabort?: () => void;
	onloadend?: () => void;
	status = 0;
	responseText = '';
	url = '';
	method = '';
	body?: FormData;

	open(method: string, url: string) {
		this.method = method;
		this.url = url;
	}
	send(body: FormData) {
		this.body = body;
	}
	abort() {
		this.onabort?.();
	}
	answer(status: number, body: string) {
		this.status = status;
		this.responseText = body;
		this.onload?.();
	}
}

function start(overrides: Partial<typeof target> = {}) {
	const request = new FakeRequest();
	const port = createHttpFileUploadPort({
		createRequest: () => request as unknown as XMLHttpRequest
	});
	const controller = new AbortController();
	const onProgress = vi.fn();
	const upload = port.upload({ ...target, ...overrides }, file, {
		signal: controller.signal,
		onProgress
	});
	const refused = () => upload.then(() => null).catch((err: FileUploadError) => err);
	return { request, controller, onProgress, upload, refused };
}

describe('http file upload port', () => {
	test('sends one part for the field and returns the stored file', async () => {
		const { request, onProgress, upload } = start();
		const url = new URL(request.url, 'http://x');
		expect([request.method, url.pathname]).toEqual(['POST', '/api/org/files']);
		expect(Object.fromEntries(url.searchParams)).toEqual(target);
		expect([...request.body!.values()]).toHaveLength(1);

		request.upload.onprogress?.({ lengthComputable: true, loaded: 1, total: 4 });
		request.upload.onprogress?.({ lengthComputable: false, loaded: 2, total: 0 });
		expect(onProgress.mock.calls).toEqual([[0.25]]);

		request.answer(201, JSON.stringify(stored));
		await expect(upload).resolves.toEqual(stored);
	});

	test('names no instance where the Task starts one', () => {
		const url = new URL(start({ instance: '', jobInstanceId: '' }).request.url, 'http://x');
		expect(url.searchParams.has('instance')).toBe(false);
		expect(url.searchParams.has('jobInstanceId')).toBe(false);
	});

	test.each([
		[413, '{"code":"too-large","message":"no","maxBytes":7}', 'too-large', 7],
		[409, '{"code":"closed","message":"no"}', 'closed', undefined],
		[401, 'unauthorized', 'signed-out', undefined],
		[403, 'email verification required', 'forbidden', undefined],
		[413, '<html>proxy</html>', 'too-large', undefined],
		[502, '', 'failed', undefined],
		[200, '<html>a page</html>', 'failed', undefined]
	])('%d %s is %s', async (status, body, code, maxBytes) => {
		const { request, refused } = start();
		request.answer(status, body);
		expect(await refused()).toMatchObject({ code, maxBytes });
	});

	test('the number of files allowed comes along', async () => {
		const { request, refused } = start();
		request.answer(409, '{"code":"too-many-uploads","message":"no","max":100}');
		expect(await refused()).toMatchObject({ code: 'too-many-uploads', max: 100 });
	});

	test('a dropped connection and a cancel both end the upload', async () => {
		const dropped = start();
		dropped.request.onerror?.();
		expect(await dropped.refused()).toMatchObject({ code: 'connection' });

		const cancelled = start();
		const abort = vi.spyOn(cancelled.request, 'abort');
		cancelled.controller.abort();
		expect(abort).toHaveBeenCalledOnce();
		expect(await cancelled.refused()).toMatchObject({ code: 'connection' });
	});
});

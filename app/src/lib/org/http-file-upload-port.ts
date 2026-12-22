import { FileUploadError, type FileUploadPort, type FileUploadTarget } from './file-upload-port.js';
import { isFileValue } from './file-value.js';
import { appendStreamScope } from './stream-scope.js';

export type HttpFileUploadPortOptions = {
	createRequest?: () => XMLHttpRequest;
	/** Origin prefix; empty = same-origin (Go hosts `/app` + `/api/org/…`). */
	baseUrl?: string;
};

function uploadQuery(target: FileUploadTarget): string {
	const params = appendStreamScope(
		new URLSearchParams({ jobId: target.jobId, taskId: target.taskId, field: target.field }),
		{ stream: target.stream, instance: target.instance }
	);
	if (target.jobInstanceId) params.set('jobInstanceId', target.jobInstanceId);
	return params.toString();
}

function parseBody(text: string): Record<string, unknown> {
	try {
		const body: unknown = JSON.parse(text);
		return body !== null && typeof body === 'object' ? (body as Record<string, unknown>) : {};
	} catch {
		return {};
	}
}

// The session gate and proxies answer in plain text.
const CODE_BY_STATUS: Record<number, string> = {
	401: 'signed-out',
	403: 'forbidden',
	413: 'too-large'
};

function refusal(status: number, body: Record<string, unknown>): FileUploadError {
	return new FileUploadError(
		typeof body.code === 'string' ? body.code : (CODE_BY_STATUS[status] ?? 'failed'),
		{
			message: typeof body.message === 'string' ? body.message : undefined,
			maxBytes: typeof body.maxBytes === 'number' ? body.maxBytes : undefined,
			max: typeof body.max === 'number' ? body.max : undefined
		}
	);
}

export function createHttpFileUploadPort(options: HttpFileUploadPortOptions = {}): FileUploadPort {
	// fetch reports no upload progress.
	const createRequest = options.createRequest ?? (() => new XMLHttpRequest());
	const base = options.baseUrl ?? '';

	return {
		upload(target, file, { signal, onProgress }) {
			return new Promise((resolve, reject) => {
				const lost = () => reject(new FileUploadError('connection'));
				if (signal.aborted) return lost();
				const xhr = createRequest();
				const abort = () => xhr.abort();
				signal.addEventListener('abort', abort, { once: true });
				xhr.upload.onprogress = (event) => {
					if (event.lengthComputable && event.total > 0) onProgress(event.loaded / event.total);
				};
				xhr.onload = () => {
					const body = parseBody(xhr.responseText);
					const ok = xhr.status >= 200 && xhr.status < 300;
					if (ok && isFileValue(body)) resolve(body);
					else reject(refusal(xhr.status, body));
				};
				xhr.onerror = lost;
				xhr.onabort = lost;
				xhr.onloadend = () => signal.removeEventListener('abort', abort);
				xhr.open('POST', `${base}/api/org/files?${uploadQuery(target)}`);
				xhr.withCredentials = true;
				const form = new FormData();
				form.append('file', file, file.name);
				xhr.send(form);
			});
		}
	};
}

import type { FileValue } from './file-value.js';

/** The File field that will take the upload. */
export type FileUploadTarget = {
	stream: string;
	/** Empty for the Task that starts a stream instance. */
	instance: string;
	jobId: string;
	taskId: string;
	/** Empty for the Task that starts its Job. */
	jobInstanceId: string;
	/** Property path as the bundle gives it, e.g. `panels[].reports`. */
	field: string;
};

export type FileSendOptions = {
	/** Aborting drops the upload; the promise then rejects. */
	signal: AbortSignal;
	/** Share of the bytes that left the browser, 0 to 1. */
	onProgress: (share: number) => void;
};

export type FileUploadPort = {
	/** Rejects with FileUploadError. */
	upload(target: FileUploadTarget, file: File, options: FileSendOptions): Promise<FileValue>;
};

/**
 * `code` is the server's own, or one of ours: `connection` when no answer came, `signed-out`
 * when the session gate refused.
 */
export class FileUploadError extends Error {
	readonly code: string;
	readonly maxBytes?: number;
	readonly max?: number;

	constructor(code: string, options: { message?: string; maxBytes?: number; max?: number } = {}) {
		super(options.message ?? code);
		this.name = 'FileUploadError';
		this.code = code;
		this.maxBytes = options.maxBytes;
		this.max = options.max;
	}
}

import { SvelteSet } from 'svelte/reactivity';

import * as m from '#lib/paraglide/messages.js';

import {
	FileUploadError,
	type FileUploadPort,
	type FileUploadTarget
} from '../file-upload-port.js';
import type { FileValue } from '../file-value.js';
import { refuseBeforeSending, uploadFailure, type FileUploadOptions } from './file-upload-model.js';

export type UploadRow = {
	id: number;
	file: File;
	/** Null while it runs. */
	failure: { message: string; canRetry: boolean } | null;
	/** Share sent, 0 to 1. */
	progress: number;
};

/** An upload that did not make it before its form closed. */
export type ParkedUpload = {
	/** Where its field is in the form value, list positions included. */
	path: string;
	file: File;
	failure: { message: string; canRetry: boolean };
};

export type FormUploadsDeps = {
	port: () => FileUploadPort;
	target: () => Omit<FileUploadTarget, 'field'>;
	/** Before each upload starts. */
	onStart: () => void;
	parked?: readonly ParkedUpload[];
};

export type FieldUploadsDeps = {
	options: () => FileUploadOptions;
	/** How many files the form value holds for this field. */
	held: () => number;
	onUploaded: (file: FileValue) => void;
};

/** Every upload of one open Task form. */
export class FormUploads {
	readonly #deps: FormUploadsDeps;
	readonly #fields = new SvelteSet<FieldUploads>();
	#parked: readonly ParkedUpload[];
	#leaving: ParkedUpload[] = [];

	constructor(deps: FormUploadsDeps) {
		this.#deps = deps;
		this.#parked = deps.parked ?? [];
	}

	get running(): boolean {
		return [...this.#fields].some((field) => field.running);
	}

	open(path: string, deps: FieldUploadsDeps): FieldUploads {
		const mine = this.#parked.filter((upload) => upload.path === path);
		this.#parked = this.#parked.filter((upload) => upload.path !== path);
		const field = new FieldUploads({ ...this.#deps, ...deps }, path, mine, () => {
			// A form and its fields go in one stroke, fields first, while a removed list row
			// goes alone: only what is still here right after was left by a closing form.
			this.#leaving.push(...field.park());
			this.#fields.delete(field);
			queueMicrotask(() => (this.#leaving = []));
		});
		this.#fields.add(field);
		return field;
	}

	/** The form goes away: stops what runs and returns everything that did not arrive. */
	close(): ParkedUpload[] {
		return [
			...this.#parked,
			...this.#leaving,
			...[...this.#fields].flatMap((field) => field.park())
		];
	}

	/** The person starts over: stops and forgets everything. */
	discard(): void {
		this.#parked = [];
		for (const field of this.#fields) field.stopAll();
	}
}

/** The uploads of one File field that have not become part of the form value. */
export class FieldUploads {
	/** Kept current by the field: a row above it can go away. */
	path: string;
	/** Closes the field, as when its list row is removed. */
	readonly leave: () => void;
	rows = $state.raw<UploadRow[]>([]);
	/** Last thing that happened, for screen readers. */
	said = $state('');
	/** Names the files that found no room, until the next choice. */
	leftOut = $state('');

	readonly #deps: FormUploadsDeps & FieldUploadsDeps;
	// Only decides whether an answer still counts; the rows are what renders.
	// eslint-disable-next-line svelte/prefer-svelte-reactivity
	readonly #sending = new Map<number, AbortController>();
	#nextId = 1;

	constructor(
		deps: FormUploadsDeps & FieldUploadsDeps,
		path: string,
		parked: readonly ParkedUpload[],
		leave: () => void
	) {
		this.#deps = deps;
		this.path = path;
		this.leave = leave;
		this.rows = parked.map(({ file, failure }) => ({
			id: this.#nextId++,
			file,
			failure,
			progress: 0
		}));
	}

	get running(): boolean {
		return this.rows.some((row) => row.failure === null);
	}

	/** A list that takes no more files, counting the ones on their way. */
	get full(): boolean {
		const { many, max } = this.#deps.options();
		if (!many || !max) return false;
		const onTheWay = this.rows.filter((row) => row.failure === null).length;
		return this.#deps.held() + onTheWay >= max;
	}

	choose(files: readonly File[]): void {
		if (files.length === 0) return;
		this.leftOut = '';
		if (!this.#deps.options().many) {
			this.stopAll();
			this.#add(files[0]);
			return;
		}
		const leftOut = files.filter((file) => {
			if (this.full) return true;
			this.#add(file);
			return false;
		});
		if (leftOut.length > 0) this.#noRoomFor(leftOut);
	}

	retry(id: number): void {
		const row = this.rows.find((r) => r.id === id);
		if (!row?.failure?.canRetry) return;
		this.leftOut = '';
		if (this.full) {
			this.#noRoomFor([row.file]);
			return;
		}
		this.#patch(id, { failure: null, progress: 0 });
		this.#send(id, row.file);
	}

	/** Cancels a running upload, or takes away a failed one. */
	drop(id: number): void {
		const row = this.rows.find((r) => r.id === id);
		if (!row) return;
		const name = row.file.name;
		this.said = row.failure ? m.file_removed({ name }) : m.file_cancelled({ name });
		this.#stop(id);
		this.rows = this.rows.filter((r) => r.id !== id);
	}

	stopAll(): void {
		for (const id of [...this.#sending.keys()]) this.#stop(id);
		this.rows = [];
	}

	park(): ParkedUpload[] {
		const parked = this.rows.map(({ file, failure }) => ({
			path: this.path,
			file,
			failure: failure ?? {
				message: m.file_error_form_closed({ name: file.name }),
				canRetry: true
			}
		}));
		this.stopAll();
		return parked;
	}

	#add(file: File): void {
		const id = this.#nextId++;
		const refused = refuseBeforeSending(this.#deps.options(), file);
		if (refused) {
			const failure = { message: refused, canRetry: false };
			this.rows = [...this.rows, { id, file, failure, progress: 0 }];
			this.said = refused;
			return;
		}
		this.rows = [...this.rows, { id, file, failure: null, progress: 0 }];
		this.#send(id, file);
	}

	#noRoomFor(files: readonly File[]): void {
		const names = files.map((file) => file.name).join(', ');
		this.leftOut = m.file_error_too_many({ max: this.#deps.options().max ?? 0, names });
		this.said = this.leftOut;
	}

	#send(id: number, file: File): void {
		const sending = new AbortController();
		this.#sending.set(id, sending);
		this.said = m.file_uploading({ name: file.name });
		this.#deps.onStart();
		// False when it was cancelled in the meantime, or sent anew.
		const settle = () => this.#sending.get(id) === sending && this.#sending.delete(id);
		const target = { ...this.#deps.target(), field: this.#deps.options().field };
		this.#deps
			.port()
			.upload(target, file, {
				signal: sending.signal,
				onProgress: (progress) => {
					if (this.#sending.get(id) === sending) this.#patch(id, { progress });
				}
			})
			.then(
				(value) => {
					if (!settle()) return;
					this.#deps.onUploaded(value);
					this.rows = this.rows.filter((r) => r.id !== id);
					this.said = m.file_uploaded({ name: file.name });
				},
				(err: unknown) => {
					if (!settle()) return;
					const error = err instanceof FileUploadError ? err : new FileUploadError('failed');
					const failure = uploadFailure(error, this.#deps.options(), file);
					this.#patch(id, { failure });
					this.said = failure.message;
				}
			);
	}

	#stop(id: number): void {
		const sending = this.#sending.get(id);
		this.#sending.delete(id);
		sending?.abort();
	}

	#patch(id: number, change: Partial<UploadRow>): void {
		this.rows = this.rows.map((row) => (row.id === id ? { ...row, ...change } : row));
	}
}

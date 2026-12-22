import { SvelteSet } from 'svelte/reactivity';

import * as m from '#lib/paraglide/messages.js';

import {
	FileUploadError,
	type FileUploadPort,
	type FileUploadTarget
} from '../file-upload-port.js';
import type { FileValue } from '../file-value.js';
import {
	refuseBeforeSending,
	type FileUploadOptions,
	type UploadFailure
} from './file-upload-model.js';
import { uploadFailure } from '../refusal-text.js';

/** The server too stores only a few files at once: more would keep other people waiting. */
const MAX_SENDING = 3;

export type FormUploadsDeps = {
	port: () => FileUploadPort;
	target: () => Omit<FileUploadTarget, 'field'>;
	/** Before a file is sent or waits for its turn. */
	onStart: () => void;
};

export type FieldUploadsDeps = {
	options: () => FileUploadOptions;
	/** How many files the form value holds for this field. */
	held: () => number;
	/** Smaller files arrive first: `inOrder` puts a list back as it was chosen. */
	onUploaded: (file: FileValue, inOrder: (files: readonly FileValue[]) => FileValue[]) => void;
};

/** A chosen file that is not part of the form value yet. */
export class UploadRow {
	readonly id: number;
	readonly file: File;
	/** Null while it waits or runs. */
	failure = $state.raw<UploadFailure | null>(null);
	/** Its turn has not come yet. */
	waiting = $state(false);
	/** Share sent, 0 to 1. */
	progress = $state(0);

	constructor(id: number, file: File) {
		this.id = id;
		this.file = file;
	}
}

/** A row whose field is not on screen, and where that field is in the form value. */
type AwayRow = { path: string; row: UploadRow };

/**
 * Every upload of one Draft. It outlives the forms that show the Draft: changing the scope tab
 * puts a new form in place of the old one, in an order that is up to Svelte.
 */
export class FormUploads {
	#deps!: FormUploadsDeps;
	readonly #fields = new SvelteSet<FieldUploads>();
	#away = $state.raw<readonly AwayRow[]>([]);
	/** Forms open now, and how many ever were. */
	#open = 0;
	#joined = 0;
	#queue: { row: UploadRow; options: FileUploadOptions }[] = [];
	// Only decides whether an answer still counts; the rows are what renders.
	// eslint-disable-next-line svelte/prefer-svelte-reactivity
	readonly #sending = new Map<UploadRow, AbortController>();
	#nextId = 1;
	/** The row each stored file came from. */
	// Read when a file arrives, never rendered.
	// eslint-disable-next-line svelte/prefer-svelte-reactivity
	readonly #rowOf = new Map<string, number>();

	/** A form opens. It takes over the uploads of the one before it, even if that is still there. */
	join(deps: FormUploadsDeps): void {
		this.#deps = deps;
		this.#open++;
		this.#joined++;
		for (const field of this.#fields) this.#setAside(field);
	}

	/**
	 * A form closes. Unless another one takes over, what runs stops, and waits to be shown and
	 * retried when the form is opened again; `onClosed` comes after that.
	 */
	leave(onClosed: () => void): void {
		this.#open--;
		queueMicrotask(() => {
			if (this.#open > 0) return;
			const cut = this.#away.map(({ row }) => row).filter((row) => row.failure === null);
			this.stop(cut);
			for (const row of cut) row.failure = formClosed(row.file);
			onClosed();
		});
	}

	/** True also for uploads that wait for their turn. */
	get running(): boolean {
		return this.#rows.some((row) => row.failure === null);
	}

	/** Why the form cannot be sent yet, or null: every file it shows must be stored first. */
	get submitHold(): string | null {
		if (this.running) return m.file_wait_for_upload();
		const failed = [...this.#fields].flatMap((field) => field.rows.map((row) => row.file.name));
		return failed.length > 0 ? m.file_not_uploaded({ names: failed.join(', ') }) : null;
	}

	get empty(): boolean {
		return this.#rows.length === 0;
	}

	get #rows(): UploadRow[] {
		return [
			...[...this.#fields].flatMap((field) => field.rows),
			...this.#away.map(({ row }) => row)
		];
	}

	openField(path: string, deps: FieldUploadsDeps): FieldUploads {
		const rows = this.#away.filter((away) => away.path === path).map(({ row }) => row);
		this.#away = this.#away.filter((away) => away.path !== path);
		const field = new FieldUploads(this, path, deps, rows);
		this.#fields.add(field);
		return field;
	}

	closeField(field: FieldUploads): void {
		this.#fields.delete(field);
		const left = this.#setAside(field);
		const joined = this.#joined;
		// A removed list row takes its uploads along. A form that closes, or gives way to
		// another, lets go of its fields in the same stroke, and then the uploads stay.
		queueMicrotask(() => {
			if (this.#open === 0 || this.#joined !== joined) return;
			const gone = left.filter((away) => this.#away.includes(away));
			this.#away = this.#away.filter((away) => !gone.includes(away));
			this.stop(gone.map(({ row }) => row));
		});
	}

	/** The person starts over: stops and forgets everything. */
	discard(): void {
		this.stop(this.#rows);
		this.#away = [];
		for (const field of this.#fields) field.rows = [];
	}

	newRow(file: File): UploadRow {
		return new UploadRow(this.#nextId++, file);
	}

	stored(row: UploadRow, file: FileValue): void {
		this.#rowOf.set(file.fileId, row.id);
	}

	/** Files as they were chosen; those from before this form opened come first. */
	inOrder(files: readonly FileValue[]): FileValue[] {
		const rank = ({ fileId }: FileValue) => this.#rowOf.get(fileId) ?? 0;
		return files.toSorted((a, b) => rank(a) - rank(b));
	}

	send(row: UploadRow, options: FileUploadOptions): void {
		row.failure = null;
		row.progress = 0;
		row.waiting = true;
		this.#deps.onStart();
		this.#say(row, m.file_waiting_name({ name: row.file.name }));
		this.#queue.push({ row, options });
		this.#sendNext();
	}

	stop(rows: readonly UploadRow[]): void {
		this.#queue = this.#queue.filter(({ row }) => !rows.includes(row));
		for (const row of rows) {
			const sending = this.#sending.get(row);
			this.#sending.delete(row);
			sending?.abort();
		}
		this.#sendNext();
	}

	#sendNext(): void {
		while (this.#sending.size < MAX_SENDING) {
			const next = this.#queue.shift();
			if (!next) return;
			this.#start(next.row, next.options);
		}
	}

	#start(row: UploadRow, options: FileUploadOptions): void {
		const { file } = row;
		const sending = new AbortController();
		this.#sending.set(row, sending);
		row.waiting = false;
		this.#say(row, m.file_uploading({ name: file.name }));
		// False when it was cancelled in the meantime, or sent anew.
		const settle = () => {
			if (this.#sending.get(row) !== sending) return false;
			this.#sending.delete(row);
			this.#sendNext();
			return true;
		};
		this.#deps
			.port()
			.upload({ ...this.#deps.target(), field: options.field }, file, {
				signal: sending.signal,
				onProgress: (progress) => {
					if (this.#sending.get(row) === sending) row.progress = progress;
				}
			})
			.then(
				(value) => {
					if (!settle()) return;
					const field = this.#fieldOf(row);
					// Without its field the file has nowhere to go: say so once the field is back.
					if (field) field.take(row, value);
					else row.failure = formClosed(file);
				},
				(err: unknown) => {
					if (!settle()) return;
					const error = err instanceof FileUploadError ? err : new FileUploadError('failed');
					row.failure = uploadFailure(error, options, file);
					this.#say(row, row.failure.message);
				}
			);
	}

	#setAside(field: FieldUploads): AwayRow[] {
		const rows = field.rows.map((row) => ({ path: field.path, row }));
		field.rows = [];
		this.#away = [...this.#away, ...rows];
		return rows;
	}

	#fieldOf(row: UploadRow): FieldUploads | undefined {
		return [...this.#fields].find((field) => field.rows.includes(row));
	}

	#say(row: UploadRow, text: string): void {
		const field = this.#fieldOf(row);
		if (field) field.said = text;
	}
}

function formClosed({ name }: File): UploadFailure {
	return { message: m.file_error_form_closed({ name }), canRetry: true };
}

/** The uploads of one File field that have not become part of the form value. */
export class FieldUploads {
	/** Kept current by the field: a row above it can go away. */
	path: string;
	rows = $state.raw<readonly UploadRow[]>([]);
	/** Last thing that happened, for screen readers. */
	said = $state('');
	/** Names the files that found no room, until the next choice. */
	leftOut = $state('');

	readonly #form: FormUploads;
	readonly #deps: FieldUploadsDeps;

	constructor(form: FormUploads, path: string, deps: FieldUploadsDeps, rows: readonly UploadRow[]) {
		this.#form = form;
		this.path = path;
		this.#deps = deps;
		this.rows = rows;
	}

	/** The field goes away, with its list row or with the whole form. */
	leave(): void {
		this.#form.closeField(this);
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
			this.#form.stop(this.rows);
			this.rows = [];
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

	retry(row: UploadRow): void {
		if (!row.failure?.canRetry) return;
		this.leftOut = '';
		if (this.full) {
			this.#noRoomFor([row.file]);
			return;
		}
		this.#form.send(row, this.#deps.options());
	}

	/** Cancels an upload, or takes away a failed one. */
	drop(row: UploadRow): void {
		const { name } = row.file;
		this.said = row.failure ? m.file_removed({ name }) : m.file_cancelled({ name });
		this.rows = this.rows.filter((r) => r !== row);
		this.#form.stop([row]);
	}

	/** The file arrived. */
	take(row: UploadRow, file: FileValue): void {
		this.#form.stored(row, file);
		this.#deps.onUploaded(file, (files) => this.#form.inOrder(files));
		this.rows = this.rows.filter((r) => r !== row);
		this.said = m.file_uploaded({ name: row.file.name });
	}

	#add(file: File): void {
		const row = this.#form.newRow(file);
		const refused = refuseBeforeSending(this.#deps.options(), file);
		this.rows = [...this.rows, row];
		if (refused) {
			row.failure = { message: refused, canRetry: false };
			this.said = refused;
			return;
		}
		this.#form.send(row, this.#deps.options());
	}

	#noRoomFor(files: readonly File[]): void {
		const names = files.map((file) => file.name).join(', ');
		this.leftOut = m.file_error_too_many({ max: this.#deps.options().max ?? 0, names });
		this.said = this.leftOut;
	}
}

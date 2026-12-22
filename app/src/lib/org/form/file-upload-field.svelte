<script lang="ts" module>
	import type { FieldCommonProps } from '@sjsf/form';

	import type { FileValue } from '../file-value.js';

	// Not `fileField`: the form library declares that name for its own data-URL field.
	declare module '@sjsf/form' {
		interface FoundationalComponents {
			fileUploadField: Record<string, never>;
		}
		interface ComponentProps {
			fileUploadField: FieldCommonProps<FileValue | FileValue[] | undefined>;
		}
		interface ComponentBindings {
			fileUploadField: 'value';
		}
		interface ActionFields {
			fileUploadField: Record<string, never>;
		}
		interface UiOptions {
			/** Upload control of a File field, projected by Go from the Config. */
			fileUpload?: unknown;
		}
	}
</script>

<script lang="ts">
	import {
		getComponent,
		getFieldErrors,
		getFormContext,
		getId,
		getPseudoId,
		updateFieldErrors,
		type ComponentProps
	} from '@sjsf/form';
	import Camera from '@lucide/svelte/icons/camera';
	import Paperclip from '@lucide/svelte/icons/paperclip';
	import RotateCw from '@lucide/svelte/icons/rotate-cw';
	import X from '@lucide/svelte/icons/x';
	import { onDestroy, tick, untrack } from 'svelte';

	import * as m from '#lib/paraglide/messages.js';

	import { filesIn, formatFileSize } from '../file-value.js';
	import {
		acceptsImages,
		parseFileUploadOptions,
		uploadHelp,
		type FileUploadOptions
	} from './file-upload-model.js';
	import { tryGetFormUploadsContext } from './form-uploads-context.js';

	let { config, value = $bindable(), uiOption }: ComponentProps['fileUploadField'] = $props();

	const NO_OPTIONS: FileUploadOptions = { field: '', many: false, accept: [] };

	const ctx = getFormContext();
	const projected = $derived(parseFileUploadOptions(uiOption('fileUpload')));
	const opts = $derived(projected ?? NO_OPTIONS);
	const files = $derived(filesIn(value));

	const uploads = tryGetFormUploadsContext()?.openField(
		untrack(() => JSON.stringify(config.path)),
		{
			options: () => opts,
			held: () => files.length,
			onUploaded: (file) => {
				const position = files.length;
				void keepFocus(position, () => {
					value = opts.many ? [...files, file] : file;
					updateFieldErrors(ctx, config.path, []);
				});
			}
		}
	);
	$effect(() => {
		if (uploads) uploads.path = JSON.stringify(config.path);
	});
	onDestroy(() => uploads?.leave());

	const rows = $derived(uploads?.rows ?? []);
	const disabled = $derived(!projected || !uploads || uploads.full);
	const imageTypes = $derived(opts.accept.filter((type) => type.startsWith('image/')));

	const Template = $derived(getComponent(ctx, 'fieldTemplate', config));
	const errors = $derived(getFieldErrors(ctx, config.path));
	const id = $derived(getId(ctx, config.path));
	const describedBy = $derived(
		[
			`${id}-upload-help`,
			uploads?.leftOut ? `${id}-upload-left-out` : '',
			...rows.filter((row) => row.failure).map((row) => `${id}-upload-${row.id}`),
			...(['description', 'help', 'errors'] as const).map((part) =>
				getPseudoId(ctx, config.path, part)
			)
		]
			.filter(Boolean)
			.join(' ')
	);
	const chooseText = $derived(
		opts.many ? m.file_choose_many() : files.length > 0 ? m.file_choose_other() : m.file_choose()
	);

	let root = $state<HTMLElement | null>(null);
	let input = $state<HTMLInputElement | null>(null);

	/** Not every screen reader reads aria-required on a file input, so the name says it. */
	function named(action: string): string {
		const { title, required } = config;
		if (!title) return action;
		return required ? m.file_control_required({ title, action }) : `${title}: ${action}`;
	}

	/** The focused button can go away with its row: move on to the row that took its place. */
	async function keepFocus(position: number, change: () => void) {
		const inside = root?.contains(document.activeElement) ?? false;
		change();
		if (!inside) return;
		await tick();
		const active = document.activeElement;
		if (active && active !== document.body && !active.matches(':disabled')) return;
		const buttons = root?.querySelectorAll<HTMLElement>('[data-row-remove]') ?? [];
		(buttons[Math.min(position, buttons.length - 1)] ?? input)?.focus();
	}

	function choose(event: Event & { currentTarget: HTMLInputElement }) {
		const picked = [...(event.currentTarget.files ?? [])];
		// Else choosing the same file again fires no event.
		event.currentTarget.value = '';
		void keepFocus(Infinity, () => uploads?.choose(picked));
	}

	function remove(position: number) {
		const file = files[position];
		void keepFocus(position, () => {
			const rest = files.filter((_, i) => i !== position);
			// An empty list is refused where a missing one is not.
			value = opts.many && rest.length > 0 ? rest : undefined;
			if (uploads) {
				uploads.leftOut = '';
				uploads.said = m.file_removed({ name: file.name });
			}
		});
	}
</script>

{#snippet removeButton(label: string, onclick: () => void)}
	<button
		type="button"
		class="file-upload__icon-button"
		aria-label={label}
		title={label}
		data-row-remove
		{onclick}
	>
		<X class="size-4" aria-hidden="true" />
	</button>
{/snippet}

<Template
	type="template"
	showTitle={true}
	useLabel={true}
	widgetType="textWidget"
	{uiOption}
	{value}
	{config}
	{errors}
>
	<div bind:this={root} class="file-upload" data-testid="file-upload" data-field={opts.field}>
		{#if files.length > 0 || rows.length > 0}
			<ul class="file-upload__list">
				{#each files as file, position (file.fileId)}
					<li class="file-upload__row" data-testid="file-upload-file">
						<Paperclip class="size-4 shrink-0" aria-hidden="true" />
						<span class="file-upload__name">
							{file.name} <span class="file-upload__size">{formatFileSize(file.size)}</span>
						</span>
						{@render removeButton(m.file_remove({ name: file.name }), () => remove(position))}
					</li>
				{/each}
				{#each rows as row, i (row.id)}
					{@const name = row.file.name}
					{@const percent = Math.floor(row.progress * 100)}
					<li class="file-upload__row" data-testid="file-upload-row">
						<div class="file-upload__name">
							{name} <span class="file-upload__size">{formatFileSize(row.file.size)}</span>
							{#if row.failure}
								<p id="{id}-upload-{row.id}" class="file-upload__failure">{row.failure.message}</p>
							{:else if row.waiting}
								<p class="file-upload__waiting">{m.file_waiting()}</p>
							{:else}
								<div class="file-upload__progress">
									<div
										class="file-upload__track"
										role="progressbar"
										aria-label={m.file_uploading({ name })}
										aria-valuemin="0"
										aria-valuemax="100"
										aria-valuenow={percent}
									>
										<div class="file-upload__bar" style:width="{percent}%"></div>
									</div>
									<span class="file-upload__size" aria-hidden="true">
										{percent < 100 ? `${percent}%` : m.file_checking()}
									</span>
								</div>
							{/if}
						</div>
						{#if row.failure?.canRetry}
							<button
								type="button"
								class="file-upload__button"
								aria-label={m.file_retry_name({ name })}
								onclick={() =>
									keepFocus(files.length + i, () => {
										uploads?.retry(row);
									})}
							>
								<RotateCw class="size-4" aria-hidden="true" />
								{m.file_retry()}
							</button>
						{/if}
						{@render removeButton(
							row.failure ? m.file_remove({ name }) : m.file_cancel({ name }),
							() => keepFocus(files.length + i, () => uploads?.drop(row))
						)}
					</li>
				{/each}
			</ul>
		{/if}

		<div class="file-upload__choices">
			<div class="file-upload__choice">
				<input
					bind:this={input}
					{id}
					type="file"
					class="file-upload__input"
					accept={opts.accept.join(',') || undefined}
					multiple={opts.many}
					{disabled}
					aria-label={named(chooseText)}
					aria-describedby={describedBy}
					aria-invalid={errors.length > 0 || undefined}
					onchange={choose}
				/>
				<label for={id} class="file-upload__button">
					<Paperclip class="size-4" aria-hidden="true" />
					{chooseText}
				</label>
			</div>
			{#if acceptsImages(opts.accept)}
				<!-- Android's photo picker offers no camera for the input above. -->
				<div class="file-upload__choice file-upload__choice--camera">
					<input
						id="{id}-camera"
						type="file"
						class="file-upload__input"
						accept={imageTypes.join(',') || 'image/*'}
						capture="environment"
						{disabled}
						aria-label={named(m.file_take_photo())}
						aria-describedby={describedBy}
						onchange={choose}
					/>
					<label for="{id}-camera" class="file-upload__button">
						<Camera class="size-4" aria-hidden="true" />
						{m.file_take_photo()}
					</label>
				</div>
			{/if}
		</div>

		<p id="{id}-upload-help" class="file-upload__help">{uploadHelp(opts)}</p>
		{#if uploads?.leftOut}
			<p id="{id}-upload-left-out" class="file-upload__failure">{uploads.leftOut}</p>
		{/if}
		<p class="sr-only" role="status" data-testid="file-upload-status">{uploads?.said ?? ''}</p>
	</div>
</Template>

<style>
	.file-upload {
		display: grid;
		gap: 0.5rem;
		font-size: 0.875rem;
	}
	.file-upload__list {
		margin: 0;
		padding: 0;
		list-style: none;
		display: grid;
		gap: 0.25rem;
	}
	.file-upload__row {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		padding-inline-start: 0.625rem;
		border-radius: var(--input-radius);
		background: var(--input);
	}
	.file-upload__name {
		flex: 1;
		min-width: 0;
		padding-block: 0.375rem;
		overflow-wrap: anywhere;
	}
	.file-upload__size,
	.file-upload__waiting,
	.file-upload__help {
		color: color-mix(in srgb, var(--foreground) 70%, transparent);
	}
	.file-upload__size,
	.file-upload__waiting {
		font-size: 0.75rem;
	}
	.file-upload__size {
		white-space: nowrap;
	}
	.file-upload__waiting,
	.file-upload__help {
		margin: 0;
	}
	.file-upload__failure {
		margin: 0;
		color: var(--destructive);
	}
	.file-upload__progress {
		display: flex;
		align-items: center;
		gap: 0.5rem;
	}
	.file-upload__track {
		flex: 1;
		height: 0.375rem;
		overflow: hidden;
		border-radius: 999px;
		background: color-mix(in srgb, var(--foreground) 12%, transparent);
	}
	.file-upload__bar {
		height: 100%;
		background: var(--primary);
	}
	.file-upload__choices {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
	}
	.file-upload__choice {
		position: relative;
	}
	.file-upload__choice--camera {
		display: none;
	}
	/* Stays in the tab order and over its label, so the browser scrolls to the right place. */
	.file-upload__input {
		position: absolute;
		inset: 0;
		width: 100%;
		opacity: 0;
		pointer-events: none;
	}
	/* Array rows restyle every button inside them. */
	.file-upload .file-upload__button,
	.file-upload .file-upload__icon-button {
		display: inline-flex;
		flex-shrink: 0;
		align-items: center;
		justify-content: center;
		gap: 0.375rem;
		width: auto;
		min-width: 2.75rem;
		height: 2.75rem;
		border: 1px solid transparent;
		border-radius: var(--radius);
		font-weight: 500;
		white-space: nowrap;
		cursor: pointer;
	}
	.file-upload .file-upload__button {
		padding-inline: 0.625rem;
		border-color: var(--border);
		background: var(--input);
	}
	.file-upload__button:hover,
	.file-upload__icon-button:hover {
		background: var(--muted);
	}
	.file-upload__icon-button:focus-visible,
	.file-upload__button:focus-visible,
	.file-upload__input:focus-visible + .file-upload__button {
		border-color: var(--ring);
		outline: none;
		box-shadow: 0 0 0 3px color-mix(in srgb, var(--ring) 50%, transparent);
	}
	.file-upload__icon-button:disabled,
	.file-upload__button:disabled,
	.file-upload__input:disabled + .file-upload__button {
		opacity: 0.5;
		pointer-events: none;
	}
	@media (pointer: coarse) {
		.file-upload__choice--camera {
			display: block;
		}
	}
	@media (width >= 768px) and (pointer: fine) {
		.file-upload .file-upload__button,
		.file-upload .file-upload__icon-button {
			min-width: 2.25rem;
			height: 2.25rem;
		}
	}
</style>

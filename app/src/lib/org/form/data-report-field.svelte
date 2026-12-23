<script lang="ts" module>
	import type { FieldCommonProps } from '@sjsf/form';

	declare module '@sjsf/form' {
		interface FoundationalComponents {
			dataReportField: Record<string, never>;
		}
		interface ComponentProps {
			dataReportField: FieldCommonProps<string>;
		}
		interface ComponentBindings {
			dataReportField: 'value';
		}
		interface ActionFields {
			dataReportField: Record<string, never>;
		}
		interface UiOptions {
			/** Chrome map id from substep YAML. */
			chromeId?: string;
		}
	}
</script>

<script lang="ts">
	import { getComponent, getFieldErrors, getFormContext, type ComponentProps } from '@sjsf/form';

	import * as m from '#lib/paraglide/messages.js';

	import { getChromeContext, type ChromeRecapRowDisplay } from './chrome-context.js';
	import type { ChromeTone } from './chrome-tone.js';
	import { identityLines, originLines } from './passport-statement.js';

	let { config, value = $bindable(), uiOption }: ComponentProps['dataReportField'] = $props();
	// Parent binding only — display comes from chrome context.
	void value;

	const ctx = getFormContext();
	const chromeCtx = getChromeContext();

	const id = $derived(uiOption('chromeId') ?? String(config.path.at(-1) ?? 'chrome'));
	const display = $derived(chromeCtx.get(id));
	const title = $derived(display.title ?? null);
	const chromeError = $derived(display.error);
	const sections = $derived(display.sections ?? []);
	const rows = $derived(display.rows ?? []);
	const flatMode = $derived(rows.length > 0 && sections.length === 0);
	const empty = $derived(!flatMode && sections.length === 0);
	const leftOut = $derived(display.emailLeftOut ?? []);
	const publicFiles = $derived(display.publicFiles ?? []);
	const keptFiles = $derived(display.keptFiles ?? []);
	const passport = $derived(display.passport);
	const leftOutNames = $derived(leftOut.filter(Boolean).join(', '));

	const Template = $derived(getComponent(ctx, 'fieldTemplate', config));
	const errors = $derived(getFieldErrors(ctx, config.path));
</script>

{#snippet statusIcon(tone: ChromeTone | null | undefined)}
	{#if tone === 'warning'}
		<svg class="data-report__icon" viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
			<path
				fill="currentColor"
				d="M8 1.2 1.6 13.2a.75.75 0 0 0 .66 1.1h11.48a.75.75 0 0 0 .66-1.1L8 1.2Zm0 4.3a.7.7 0 0 1 .7.7v2.8a.7.7 0 1 1-1.4 0V6.2a.7.7 0 0 1 .7-.7Zm0 5.6a.85.85 0 1 1 0 1.7.85.85 0 0 1 0-1.7Z"
			/>
		</svg>
	{:else if tone === 'danger'}
		<svg class="data-report__icon" viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
			<path
				fill="currentColor"
				d="M8 1.25a6.75 6.75 0 1 0 0 13.5 6.75 6.75 0 0 0 0-13.5Zm2.4 4.05a.65.65 0 0 1 .92.92L8.92 8l2.4 2.4a.65.65 0 1 1-.92.92L8 8.92l-2.4 2.4a.65.65 0 1 1-.92-.92L7.08 8l-2.4-2.4a.65.65 0 0 1 .92-.92L8 7.08l2.4-2.4Z"
			/>
		</svg>
	{:else if tone === 'green'}
		<svg class="data-report__icon" viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
			<path
				fill="currentColor"
				d="M6.4 11.45 3.3 8.35a.7.7 0 0 1 1-1l2.1 2.1 5.3-5.3a.7.7 0 1 1 1 1l-5.8 5.8a.7.7 0 0 1-1 0Z"
			/>
		</svg>
	{/if}
{/snippet}

{#snippet statedLines(lines: readonly { label: string; value: string }[])}
	{#if lines.length > 0}
		<div class="data-report__stated">
			{@render reportRows(lines.map((line) => ({ ...line, error: null, tone: null })))}
		</div>
	{/if}
{/snippet}

{#snippet fileNames(names: readonly string[])}
	<ul>
		{#each names as name (name)}
			<li>{name}</li>
		{/each}
	</ul>
{/snippet}

{#snippet reportRows(rowList: readonly ChromeRecapRowDisplay[])}
	<ul class="data-report__rows">
		{#each rowList as row, index (`${row.label}:${row.value ?? ''}:${row.error ?? ''}:${index}`)}
			<li
				class={[
					'data-report__row',
					{
						'data-report__row--info': row.tone === 'info',
						'data-report__row--warning': row.tone === 'warning',
						'data-report__row--danger': row.tone === 'danger',
						'data-report__row--green': row.tone === 'green'
					}
				]}
				data-tone={row.tone ?? undefined}
			>
				<span class="data-report__label">{row.label}</span>
				{#if row.error}
					<span class="data-report__error">{row.error}</span>
				{:else}
					<span class="data-report__value">
						{@render statusIcon(row.tone)}
						{row.value ?? '…'}
					</span>
				{/if}
			</li>
		{/each}
	</ul>
{/snippet}

<Template
	type="template"
	showTitle={false}
	useLabel={false}
	widgetType="textWidget"
	{uiOption}
	value={null}
	{config}
	{errors}
>
	<section class="data-report" data-testid="data-report-field" data-chrome-id={id}>
		{#if passport}
			<p class="data-report__lead">{m.passport_preview_lead()}</p>
			{@render statedLines(identityLines(passport))}
		{/if}
		{#if title}
			<h3 class="data-report__title">{title}</h3>
		{/if}
		{#if chromeError}
			<p class="data-report__error" data-testid="data-report-error">{chromeError}</p>
		{:else if flatMode}
			{@render reportRows(rows)}
		{:else if empty && !passport}
			<p class="data-report__empty">{m.data_report_empty()}</p>
		{:else}
			{#each sections as section (section.id)}
				<article class="data-report__section" data-section-id={section.id}>
					<h4 class="data-report__load">{section.id}</h4>
					{#if section.secondaryIds && section.secondaryIds.length > 0}
						<p class="data-report__secondary">
							{m.also_secondary({ ids: section.secondaryIds.join(', ') })}
						</p>
					{/if}
					{#if section.rows && section.rows.length > 0}
						{@render reportRows(section.rows)}
					{/if}
				</article>
			{/each}
		{/if}
		{#if passport}
			{@render statedLines(originLines(passport))}
		{/if}
		{#if publicFiles.length > 0}
			<div class="data-report__files">
				<p class="data-report__warning" data-tone="warning">
					{@render statusIcon('warning')}
					<span>{m.data_report_public_files()}</span>
				</p>
				{@render fileNames(publicFiles)}
			</div>
		{/if}
		{#if keptFiles.length > 0}
			<div class="data-report__files">
				<p>{m.passport_preview_kept_files()}</p>
				{@render fileNames(keptFiles)}
			</div>
		{/if}
		{#if display.errorsLeftOut}
			<p class="data-report__left-out">{m.data_report_errors_left_out()}</p>
		{/if}
		{#if leftOut.length > 0}
			<p class="data-report__left-out">
				{leftOutNames
					? m.data_report_left_out({ names: leftOutNames })
					: m.data_report_left_out_unnamed()}
			</p>
		{/if}
	</section>
</Template>

<style>
	.data-report {
		/* The open Task is mid-grey in dark, where only nearly white text reaches 4.5:1. */
		--report-warning: light-dark(oklch(0.5 0.12 75), oklch(0.94 0.09 90));
		--report-label: light-dark(
			color-mix(in srgb, var(--foreground) 72%, transparent),
			color-mix(in srgb, var(--foreground) 92%, transparent)
		);

		margin: 0 0 1rem;
		padding: 0;
		border: none;
		background: transparent;
		box-sizing: border-box;
		width: 100%;
		max-width: 100%;
		min-width: 0;
		font-size: var(--text-sm, 0.875rem);
		line-height: var(--text-sm--line-height, calc(1.25 / 0.875));
	}

	.data-report__title {
		margin: 0 0 1rem;
		padding-bottom: 0.5rem;
		border-bottom: 1px solid var(--border);
		font-size: inherit;
		font-weight: var(--font-weight-medium);
		color: var(--foreground);
	}

	.data-report__empty {
		margin: 0;
		color: var(--org-soft-fg, color-mix(in srgb, var(--foreground) 72%, transparent));
		font-weight: var(--font-weight-medium);
	}

	.data-report__lead {
		margin: 0 0 0.75rem;
		font-weight: var(--font-weight-semibold);
		color: var(--foreground);
	}

	.data-report__stated {
		margin: 0.75rem 0;
	}

	.data-report__files p {
		margin: 0;
	}

	.data-report__files {
		margin: 0.75rem 0 0;
		color: var(--foreground);
		overflow-wrap: anywhere;
	}

	.data-report__warning {
		display: flex;
		gap: 0.35rem;
		color: var(--report-warning);
		font-weight: var(--font-weight-medium);
	}

	.data-report__warning .data-report__icon {
		margin-top: 0.2em;
	}

	.data-report__files ul {
		margin: 0.25rem 0 0;
		padding-left: 1.25rem;
		list-style: disc;
		font-weight: var(--font-weight-semibold);
	}

	.data-report__left-out {
		margin: 0.75rem 0 0;
		color: var(--report-warning);
		overflow-wrap: anywhere;
	}

	.data-report__section {
		margin: 0 0 0.75rem;
	}

	.data-report__section:last-child {
		margin-bottom: 0;
	}

	.data-report__load {
		margin: 0 0 0.25rem;
		font-size: inherit;
		font-weight: var(--font-weight-semibold);
		color: var(--foreground);
	}

	.data-report__secondary {
		margin: 0 0 0.4rem;
		color: var(--org-soft-fg, color-mix(in srgb, var(--foreground) 72%, transparent));
		font-size: inherit;
		font-weight: var(--font-weight-normal);
	}

	.data-report__rows {
		margin: 0;
		padding: 0;
		list-style: none;
		display: grid;
		gap: 0.4rem;
	}

	/* A long value must not squeeze the label to a column of letters. */
	.data-report__row {
		display: grid;
		grid-template-columns: fit-content(60%) minmax(0, 1fr);
		align-items: baseline;
		gap: 1rem;
		min-width: 0;
		font-size: inherit;
	}

	.data-report__label {
		min-width: 0;
		color: var(--report-label);
		overflow-wrap: anywhere;
	}

	.data-report__value,
	.data-report__row > .data-report__error {
		display: inline-flex;
		justify-self: end;
		align-items: center;
		gap: 0.35rem;
		min-width: 0;
		font-weight: var(--font-weight-semibold);
		overflow-wrap: anywhere;
	}

	.data-report__value {
		color: var(--foreground);
	}

	.data-report__icon {
		flex-shrink: 0;
		display: block;
	}

	.data-report__error {
		color: var(--destructive);
		font-size: inherit;
	}

	.data-report__row--info .data-report__value {
		color: var(--org-soft-fg, color-mix(in srgb, var(--foreground) 72%, transparent));
		font-weight: var(--font-weight-medium);
	}

	.data-report__row--warning .data-report__value {
		color: var(--report-warning);
	}

	.data-report__row--danger .data-report__value {
		color: var(--destructive);
	}

	.data-report__row--green .data-report__value {
		color: var(--primary);
	}
</style>

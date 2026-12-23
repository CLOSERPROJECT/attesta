<script lang="ts" module>
	import type { FieldCommonProps } from '@sjsf/form';

	declare module '@sjsf/form' {
		interface FoundationalComponents {
			passportInputField: Record<string, never>;
		}
		interface ComponentProps {
			passportInputField: FieldCommonProps<string | string[] | undefined>;
		}
		interface ComponentBindings {
			passportInputField: 'value';
		}
		interface ActionFields {
			passportInputField: Record<string, never>;
		}
		interface UiOptions {
			/** Declared Passport input, projected by Go from the Config. */
			passportInput?: unknown;
		}
	}
</script>

<script lang="ts">
	import { getComponent, getFieldErrors, getFormContext, type ComponentProps } from '@sjsf/form';
	import Scan from '@lucide/svelte/icons/scan';
	import X from '@lucide/svelte/icons/x';
	import { SvelteMap } from 'svelte/reactivity';

	import * as m from '#lib/paraglide/messages.js';
	import type { InputRef, PassportCandidate } from '#lib/org/input-candidates-port.js';
	import ScanDialog from '#lib/org/scan-dialog.svelte';
	import { formatSubmissionTimestamp } from '#lib/org/submission-table.js';
	import { Badge } from '#lib/shadcn/ui/badge/index.js';
	import { Button } from '#lib/shadcn/ui/button/index.js';

	import { tryGetPassportInputContext } from './passport-input-context.js';
	import {
		candidateIdentity,
		looksLikeDigitalLink,
		parsePassportInputOptions,
		pick,
		selectedLinks,
		unpick
	} from './passport-input-model.js';

	let { config, value = $bindable(), uiOption }: ComponentProps['passportInputField'] = $props();

	const ctx = getFormContext();
	const input = tryGetPassportInputContext();
	const opts = $derived(parsePassportInputOptions(uiOption('passportInput')));
	const ref = $derived<InputRef | null>(
		input && opts ? { stream: input.stream, kind: opts.kind, field: opts.field } : null
	);

	const Template = $derived(getComponent(ctx, 'fieldTemplate', config));
	const errors = $derived(getFieldErrors(ctx, config.path));

	const links = $derived(selectedLinks(value));
	// Chips show identity and used-in count, so selected links are hydrated into candidates.
	const known = new SvelteMap<string, PassportCandidate>();

	let open = $state(false);
	let q = $state('');
	let items = $state.raw<PassportCandidate[]>([]);
	let next = $state<string | undefined>(undefined);
	let loading = $state(false);
	let message = $state<string | null>(null);
	let scanOpen = $state(false);
	let scanBusy = $state(false);
	let generation = 0;

	function remember(list: PassportCandidate[]) {
		for (const c of list) known.set(c.digitalLink, c);
	}

	async function load(append: boolean) {
		if (!input || !ref) return;
		const gen = ++generation;
		if (!append && looksLikeDigitalLink(q)) {
			items = [];
			next = undefined;
			await resolveRaw(q.trim());
			return;
		}
		loading = true;
		try {
			const page = await input.port.list(ref, { q, cursor: append ? next : undefined });
			if (gen !== generation) return;
			remember(page.items);
			items = append ? [...items, ...page.items] : page.items;
			next = page.next;
			message = null;
		} catch (err) {
			if (gen === generation) message = err instanceof Error ? err.message : String(err);
		} finally {
			if (gen === generation) loading = false;
		}
	}

	let searchTimer: ReturnType<typeof setTimeout> | undefined;
	function onSearchInput() {
		open = true;
		clearTimeout(searchTimer);
		searchTimer = setTimeout(() => void load(false), 250);
	}

	function onFocus() {
		if (open) return;
		open = true;
		void load(false);
	}

	$effect(() => {
		const missing = links.filter((l) => !known.has(l));
		const port = input?.port;
		const r = ref;
		if (!port || !r || missing.length === 0) return;
		for (const link of missing) {
			void port
				.resolve(r, link)
				.then((res) => {
					if (res.candidate) known.set(link, res.candidate);
				})
				.catch(() => {});
		}
	});

	function choose(c: PassportCandidate) {
		if (!opts) return;
		known.set(c.digitalLink, c);
		const result = pick(opts, value, c.digitalLink);
		value = result.value;
		message = result.refused === 'max' ? m.passport_input_max({ max: opts.max ?? 0 }) : null;
		if (!opts.many) open = false;
	}

	function remove(link: string) {
		if (!opts) return;
		value = unpick(opts, value, link);
	}

	function refusalMessage(error: { code: string; message: string } | null | undefined) {
		if (!error) return null;
		const sources = opts?.sources.join(', ') ?? '';
		switch (error.code) {
			case 'not-a-passport':
				return m.passport_input_not_a_passport();
			case 'not-found':
				return m.passport_input_not_found();
			case 'wrong-source':
				return m.passport_input_wrong_source({ sources });
		}
		return error.message;
	}

	async function resolveRaw(raw: string) {
		if (!input || !ref) return;
		scanBusy = true;
		try {
			const res = await input.port.resolve(ref, raw);
			if (res.candidate) {
				choose(res.candidate);
				q = '';
			} else message = refusalMessage(res.error);
		} catch (err) {
			message = err instanceof Error ? err.message : String(err);
		} finally {
			scanBusy = false;
		}
	}

	const onScan = resolveRaw;

	const full = $derived(!!opts?.many && opts.max !== undefined && links.length >= opts.max);
</script>

<Template
	type="template"
	showTitle={true}
	useLabel={false}
	widgetType="textWidget"
	{uiOption}
	{value}
	{config}
	{errors}
>
	{#if opts && input}
		<div class="passport-input" data-testid="passport-input" data-field={opts.field}>
			{#if links.length > 0}
				<ul class="passport-input__chips" data-testid="passport-input-chips">
					{#each links as link (link)}
						{@const c = known.get(link)}
						<li class="passport-input__chip" data-testid="passport-input-chip">
							<!-- Public Passport page is served by Go, outside the SPA router. -->
							<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
							<a href={link} target="_blank" rel="noreferrer" title={m.passport_input_open()}>
								{c ? candidateIdentity(c) : link}
							</a>
							{#if c}
								<span class="passport-input__meta">{formatSubmissionTimestamp(c.issuedAt)}</span>
							{/if}
							{#if c && c.usedIn !== undefined}
								<Badge variant="secondary">{m.passport_input_used_in({ count: c.usedIn })}</Badge>
							{/if}
							<button
								type="button"
								class="passport-input__remove"
								aria-label={m.passport_input_remove()}
								onclick={() => remove(link)}
							>
								<X class="size-3" />
							</button>
						</li>
					{/each}
				</ul>
			{/if}

			{#if !full}
				<div class="passport-input__search">
					<input
						class="passport-input__query"
						data-testid="passport-input-query"
						placeholder={m.passport_input_search()}
						autocomplete="off"
						bind:value={q}
						oninput={onSearchInput}
						onfocus={onFocus}
					/>
					<Button
						type="button"
						variant="outline"
						data-testid="passport-input-scan"
						disabled={scanBusy}
						onclick={() => (scanOpen = true)}
					>
						<Scan class="size-4" />
						{m.passport_input_scan()}
					</Button>
				</div>
			{/if}

			{#if message}
				<p class="passport-input__message" data-testid="passport-input-message">{message}</p>
			{/if}

			{#if open && !full}
				<ul class="passport-input__list" data-testid="passport-input-list">
					{#each items as c (c.digitalLink)}
						<li>
							<button
								type="button"
								class="passport-input__option"
								data-testid="passport-input-option"
								disabled={links.includes(c.digitalLink)}
								onclick={() => choose(c)}
							>
								<span>{candidateIdentity(c)}</span>
								<span class="passport-input__meta">
									{formatSubmissionTimestamp(c.issuedAt)}{c.usedIn === undefined
										? ''
										: ` · ${m.passport_input_used_in({ count: c.usedIn })}`}
								</span>
							</button>
						</li>
					{:else}
						{#if !loading}
							<li class="passport-input__meta">{m.passport_input_empty()}</li>
						{/if}
					{/each}
					{#if loading}
						<li class="passport-input__meta">{m.passport_input_loading()}</li>
					{/if}
					{#if next && !loading}
						<li>
							<Button type="button" variant="ghost" onclick={() => void load(true)}>
								{m.passport_input_more()}
							</Button>
						</li>
					{/if}
				</ul>
			{/if}
		</div>

		{#if scanOpen}
			<ScanDialog
				open={scanOpen}
				busy={scanBusy}
				onOpenChange={(next) => (scanOpen = next)}
				{onScan}
			/>
		{/if}
	{/if}
</Template>

<style>
	.passport-input {
		/* --muted-foreground is too faint to tell two Passports of one product apart. */
		--passport-id-ink: light-dark(
			color-mix(in srgb, var(--foreground) 72%, transparent),
			color-mix(in srgb, var(--foreground) 92%, transparent)
		);

		display: grid;
		/* Long ids must wrap in the column, not widen the list past it. */
		grid-template-columns: minmax(0, 1fr);
		overflow-wrap: anywhere;
		gap: 0.5rem;
	}
	.passport-input__chips,
	.passport-input__list {
		margin: 0;
		padding: 0;
		list-style: none;
		display: grid;
		gap: 0.25rem;
	}
	.passport-input__chip {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
		font-size: 0.875rem;
	}
	.passport-input__remove {
		display: inline-flex;
		cursor: pointer;
	}
	.passport-input__search {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
	}
	.passport-input__query {
		min-width: 0;
		flex: 1 1 10rem;
		border: 1px solid var(--border);
		border-radius: 0.375rem;
		background: var(--background);
		padding: 0.5rem 0.75rem;
		font-size: 0.875rem;
	}
	.passport-input__list {
		max-height: 16rem;
		overflow-y: auto;
		border: 1px solid var(--border);
		border-radius: 0.375rem;
	}
	.passport-input__option {
		display: flex;
		width: 100%;
		flex-direction: column;
		align-items: flex-start;
		padding: 0.5rem 0.75rem;
		text-align: left;
		cursor: pointer;
	}
	/* Tinted, not faded: the picked entry still has to be read. */
	.passport-input__option:disabled {
		/* A lighter tint in dark would take the date under 4.5:1. */
		background: light-dark(
			color-mix(in srgb, var(--foreground) 8%, transparent),
			color-mix(in srgb, #000 20%, transparent)
		);
		cursor: default;
	}
	.passport-input__meta {
		padding: 0 0.75rem;
		color: var(--muted-foreground);
		font-size: 0.75rem;
	}
	.passport-input__option .passport-input__meta {
		padding: 0;
	}
	.passport-input__chip .passport-input__meta,
	.passport-input__option .passport-input__meta {
		color: var(--passport-id-ink);
	}
	.passport-input__message {
		margin: 0;
		color: var(--destructive);
		font-size: 0.85rem;
	}
</style>

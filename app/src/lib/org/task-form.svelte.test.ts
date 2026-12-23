import { afterEach, describe, expect, test, vi } from 'vitest';
import { page, userEvent } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import * as m from '#lib/paraglide/messages.js';

import { CommitDomainError } from './commit-port.js';
import { ActingRoleChoice } from './form/acting-role.svelte.js';
import type { TaskFormBundle } from './form/task-form-bundle.js';
import { orgSession } from './org-app.svelte.js';
import TaskForm from './task-form.svelte';

const bundle: TaskFormBundle = {
	jobId: 'intake',
	taskId: 'weigh',
	jobInstanceId: 'L1',
	title: 'Weigh',
	surface: 'live',
	schema: { type: 'object', properties: { pallet: { type: 'string', title: 'Pallet' } } },
	uiSchema: {},
	initialData: {},
	chrome: [],
	chromeFieldIds: [],
	sealFieldIds: ['pallet'],
	bindings: { domain: {} }
};

const gone = new CommitDomainError('refused', 422, 'schema', {
	fields: [{ path: ['pallet'], keyword: 'enum', params: { allowedValues: ['B9'] } }]
});

describe('TaskForm after a refused Commit', () => {
	afterEach(() => {
		vi.restoreAllMocks();
	});

	test('shows the error on the field until it is edited or the form reopens', async () => {
		vi.spyOn(orgSession.commitPort, 'commit').mockRejectedValue(gone);
		const props = { stream: 's', instance: 'i', jobId: 'intake', taskId: 'weigh' };
		const screen = await render(TaskForm, {
			...props,
			jobInstanceId: 'L1',
			bundle,
			draftGeneration: 0
		});
		const field = page.getByRole('textbox', { name: 'Pallet' });
		const submit = page.getByRole('button', { name: /submit|invia/i });
		const error = page.getByTestId('task-submit-error');

		await userEvent.fill(field, 'B1');
		await submit.click();
		await expect.element(error).toBeInTheDocument();
		await expect.element(field).toHaveValue('B1');
		await expect.element(error).toHaveTextContent(`Pallet: ${m.form_choice_gone()}`);

		await userEvent.fill(field, 'B2');
		await expect.element(error).not.toBeInTheDocument();

		await submit.click();
		await expect.element(error).toBeInTheDocument();
		await screen.rerender({ draftGeneration: 1 });
		await expect.element(error).not.toBeInTheDocument();
		expect(document.body.textContent).not.toContain(m.form_unavailable());
	});

	test('stops a submit with no role chosen, counting each press once', async () => {
		const commit = vi.spyOn(orgSession.commitPort, 'commit').mockRejectedValue(gone);
		await render(TaskForm, {
			stream: 's',
			instance: 'i',
			jobId: 'intake',
			taskId: 'weigh',
			jobInstanceId: 'L2',
			bundle: {
				...bundle,
				jobInstanceId: 'L2',
				actingRoles: [
					{ slug: 'ins', name: 'Inspector' },
					{ slug: 'op', name: 'Operator' }
				]
			},
			draftGeneration: 0
		});
		const submit = page.getByRole('button', { name: /submit|invia/i });
		const flag = vi.spyOn(ActingRoleChoice.prototype, 'flagUnanswered');

		await userEvent.fill(page.getByRole('textbox', { name: 'Pallet' }), 'B1');
		await submit.click();
		await expect.element(page.getByText(m.acting_as_missing())).toBeInTheDocument();
		await submit.click();
		expect(flag).toHaveBeenCalledTimes(2);
		expect(commit).not.toHaveBeenCalled();

		await page.getByRole('radio', { name: 'Operator' }).click();
		await submit.click();
		await expect.poll(() => commit.mock.calls.length).toBe(1);
		expect(flag).toHaveBeenCalledTimes(3);
		expect(commit.mock.calls[0]![0].role).toBe('op');
	});
});

describe('the preview of a Passport', () => {
	const preview = (display: Record<string, unknown>): TaskFormBundle => ({
		...bundle,
		jobInstanceId: 'L3',
		schema: { type: 'object', properties: { passportSnapshot: { type: 'string' } } },
		uiSchema: {
			passportSnapshot: {
				'ui:components': { stringField: 'dataReportField' },
				'ui:options': { chromeId: 'passportSnapshot' }
			}
		},
		chrome: [{ id: 'passportSnapshot', kind: 'dataReport', expr: '{}' }],
		chromeFieldIds: ['passportSnapshot'],
		sealFieldIds: [],
		bindings: { domain: {}, chromeDisplay: { passportSnapshot: display } }
	});
	const open = (display: Record<string, unknown>) =>
		render(TaskForm, {
			stream: 's',
			instance: 'i',
			jobId: 'intake',
			taskId: 'weigh',
			jobInstanceId: 'L3',
			bundle: preview(display),
			draftGeneration: 0
		});

	test('says that there is nothing to show', async () => {
		await open({ rows: [] });
		await expect.element(page.getByText(m.data_report_empty())).toBeInTheDocument();
	});

	test('says which values an e-mail address kept off', async () => {
		await open({
			rows: [{ label: 'Weight', value: 3 }],
			emailLeftOut: ['Note', '', 'Qa · By']
		});
		await expect
			.element(page.getByText(m.data_report_left_out({ names: 'Note, Qa · By' })))
			.toBeInTheDocument();
		expect(document.body.textContent).not.toContain(m.data_report_empty());
	});

	test('says that rows with an error stay off the Passport', async () => {
		await open({
			rows: [{ label: 'Balance', value: 3, error: 'Does not add up' }],
			errorsLeftOut: true
		});
		await expect.element(page.getByText('Does not add up')).toBeInTheDocument();
		await expect.element(page.getByText(m.data_report_errors_left_out())).toBeInTheDocument();
	});

	test('names the files that become public', async () => {
		await open({
			rows: [{ label: 'Weight', value: 3 }],
			publicFiles: ['Photo 1', 'Photo 2']
		});
		const warning = page.getByText(m.data_report_public_files());
		await expect.element(warning).toBeInTheDocument();
		expect(warning.element().closest('[data-tone="warning"]')).not.toBeNull();
		const names = page.getByRole('listitem').filter({ hasText: 'Photo' });
		await expect.element(names.nth(0)).toHaveTextContent('Photo 1');
		await expect.element(names.nth(1)).toHaveTextContent('Photo 2');
	});

	test('says what everyone will read beside the facts', async () => {
		await open({
			rows: [],
			keptFiles: ['Contract'],
			passport: {
				productName: 'Gallium',
				lot: 'LOT-7',
				untp: {
					category: { code: '41601', name: 'Metals', scheme: { name: 'UN CPC' } },
					facility: { name: 'Refinery' },
					country: 'IT'
				}
			}
		});
		const preview = page.getByTestId('data-report-field');
		await expect.element(preview.getByText(m.passport_preview_lead())).toBeInTheDocument();
		const lines = preview.getByRole('listitem').elements();
		expect(lines.map((line) => line.textContent.trim().replace(/\s+/g, ' '))).toEqual([
			`${m.passport_preview_name()} Gallium`,
			`${m.passport_preview_lot()} LOT-7`,
			`${m.passport_preview_category()} Metals (UN CPC, 41601)`,
			`${m.passport_preview_facility()} Refinery`,
			`${m.passport_preview_country()} Italy (IT)`,
			'Contract'
		]);
		await expect.element(preview.getByText(m.passport_preview_kept_files())).toBeInTheDocument();
		expect(preview.element().textContent).not.toContain(m.data_report_empty());
	});

	test('does not speak of public files when there are none', async () => {
		await open({ rows: [{ label: 'Weight', value: 3 }] });
		await expect.element(page.getByText('Weight')).toBeInTheDocument();
		expect(document.body.textContent).not.toContain(m.data_report_public_files());
		expect(document.body.textContent).not.toContain(m.data_report_errors_left_out());
	});

	test('says so even when nothing that was left out can be named', async () => {
		await open({ rows: [], emailLeftOut: [''] });
		await expect.element(page.getByText(m.data_report_left_out_unnamed())).toBeInTheDocument();
	});
});

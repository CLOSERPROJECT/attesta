import { afterEach, describe, expect, test, vi } from 'vitest';
import { page, userEvent } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import * as m from '#lib/paraglide/messages.js';

import { CommitDomainError } from './commit-port.js';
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
	fields: [{ path: ['pallet'], keyword: 'enum', params: { allowedValues: [] } }]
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
});

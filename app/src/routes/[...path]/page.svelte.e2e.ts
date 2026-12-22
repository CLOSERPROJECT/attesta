import { expect, test, type Page } from '@playwright/test';

const stream = 'pv-recovery';
const instance = 'NIR-1';
const homePath = `/app/${stream}/i/${instance}`;
const playPath = `/app/${stream}/new`;
const previewPath = `/app/${stream}/preview`;
const playStartHref = `${playPath}/intake/new/register`;
const playLotStartHref = `${playPath}/lot_processing/new/weigh`;

const bootTimelineStub = {
	stream,
	instance: '',
	mode: 'boot',
	label: stream,
	status: 'active',
	steps: [
		{
			stepId: '1',
			title: 'Ingresso',
			substepCount: 1,
			expanded: true,
			substeps: [
				{
					substepId: 'intake.register',
					title: 'Registrazione',
					status: 'todo',
					statusLabel: 'todo',
					orgActionable: true,
					href: playStartHref
				}
			]
		}
	]
};

/** Boot preview: locked forms + each-job Tasks (no hollow rows).
 * `expanded: false` mirrors locked-rollup API — SPA still opens step nests; leaf bodies stay closed. */
const previewTimelineStub = {
	stream,
	instance: '',
	mode: 'boot',
	label: stream,
	status: 'active',
	steps: [
		{
			stepId: '1',
			title: 'Ingresso',
			substepCount: 1,
			expanded: false,
			status: 'locked',
			statusLabel: 'locked',
			substeps: [
				{
					substepId: 'intake.register',
					title: 'Registrazione',
					status: 'locked',
					statusLabel: 'locked',
					orgActionable: false,
					forMyRole: true,
					href: playStartHref
				}
			]
		},
		{
			stepId: '2',
			title: 'Lavorazione',
			substepCount: 1,
			expanded: false,
			status: 'locked',
			statusLabel: 'locked',
			substeps: [
				{
					substepId: 'lot_processing.weigh',
					title: 'Pesa bancali',
					status: 'locked',
					statusLabel: 'locked',
					orgActionable: false,
					forMyRole: true,
					href: playLotStartHref
				}
			]
		}
	]
};

const timelineStub = {
	stream,
	instance,
	mode: 'instance',
	label: 'Camion A',
	status: 'active',
	steps: [
		{
			stepId: '1',
			title: 'Ingresso',
			substepCount: 2,
			expanded: true,
			substeps: [
				{
					substepId: 'intake.register',
					title: 'Registrazione',
					status: 'todo',
					statusLabel: 'todo',
					orgActionable: true,
					href: `${homePath}/intake/${instance}/register`
				},
				{
					substepId: 'intake.palletWeight',
					title: 'Peso pallet',
					status: 'upcoming',
					statusLabel: 'upcoming',
					blockedReason: 'Linea occupata: lotto L2 (camion T-B)',
					href: `${homePath}/intake/${instance}/palletWeight`
				}
			]
		}
	]
};

const homeLoad = {
	org: 'feragame',
	activeConfigVersion: '1',
	configId: 'feragame-config',
	userId: 'u1',
	displayName: 'Ada',
	roles: ['administration'],
	worklist: {
		jobs: [
			{
				jobId: 'intake',
				// Instance-scoped wire suppresses anchor canStart (#361).
				canStart: false,
				repeatable: true,
				title: 'Ingresso',
				startLabel: 'Nuovo camion',
				taskIds: ['register', 'palletWeight'],
				tasks: [
					{ id: 'register', title: 'Registrazione', roles: ['administration'] },
					{ id: 'palletWeight', title: 'Peso pallet', roles: ['logistic'] }
				],
				instances: [
					{
						id: instance,
						label: 'Camion A',
						tasks: { register: 'todo', palletWeight: 'upcoming' },
						blockedReasons: {
							palletWeight: 'Linea occupata: lotto L2 (camion T-B)'
						}
					}
				]
			},
			{
				jobId: 'lot_processing',
				canStart: true,
				repeatable: true,
				title: 'Lavorazione',
				startLabel: 'Pesa bancali',
				taskIds: ['weigh'],
				tasks: [{ id: 'weigh', title: 'Pesa bancali', roles: ['logistic'] }],
				instances: []
			}
		]
	},
	taskFormBundles: []
};

const registerBundle = {
	jobId: 'intake',
	taskId: 'register',
	jobInstanceId: '',
	title: 'Registrazione',
	surface: 'live',
	schema: {
		type: 'object',
		properties: {
			note: { type: 'string', title: 'Nota' }
		}
	},
	uiSchema: {},
	initialData: {},
	chrome: [],
	chromeFieldIds: [],
	sealFieldIds: [],
	bindings: { domain: { jobInstances: [] } }
};

async function stubOrgApis(page: Page) {
	await page.route('**/api/org/streams', async (route) => {
		await route.fulfill({
			status: 200,
			contentType: 'application/json',
			body: JSON.stringify([
				{
					key: stream,
					title: 'Riciclo',
					play: { jobId: 'intake', taskId: 'register' }
				}
			])
		});
	});
	await page.route('**/api/org/domain**', async (route) => {
		await route.fulfill({
			status: 200,
			contentType: 'application/json',
			body: JSON.stringify(homeLoad)
		});
	});
	await page.route('**/api/org/timeline**', async (route) => {
		const url = new URL(route.request().url());
		const hasInstance = Boolean(url.searchParams.get('instance')?.trim());
		const isPreview = url.searchParams.get('preview') === '1';
		const body = hasInstance ? timelineStub : isPreview ? previewTimelineStub : bootTimelineStub;
		await route.fulfill({
			status: 200,
			contentType: 'application/json',
			body: JSON.stringify(body)
		});
	});
	await page.route('**/api/org/task-form**', async (route) => {
		const url = new URL(route.request().url());
		const jobId = url.searchParams.get('jobId') ?? 'intake';
		const taskId = url.searchParams.get('taskId') ?? 'register';
		const jobInstanceId = url.searchParams.get('jobInstanceId') ?? '';
		const provisional = jobInstanceId === '' || jobInstanceId === 'new';
		const rolesOk =
			taskId === 'register' ||
			taskId === 'weigh' ||
			(taskId === 'palletWeight' && homeLoad.roles.includes('logistic'));
		if (!provisional && !rolesOk && taskId === 'palletWeight') {
			await route.fulfill({ status: 403, body: 'forbidden' });
			return;
		}
		const title =
			taskId === 'register' ? 'Registrazione' : taskId === 'weigh' ? 'Pesa bancali' : taskId;
		await route.fulfill({
			status: 200,
			contentType: 'application/json',
			body: JSON.stringify({
				...registerBundle,
				jobId,
				taskId,
				jobInstanceId: provisional ? '' : jobInstanceId,
				title
			})
		});
	});
}

test('instance route auto-opens sole actionable and soft-focuses URL', async ({ page }) => {
	await stubOrgApis(page);
	await page.goto(homePath);
	await expect(page).toHaveURL(new RegExp(`${homePath}\\?task=intake%2F${instance}%2Fregister`));
	await expect(page.getByTestId('org-timeline')).toBeVisible();
	await expect(page.getByTestId('board-chrome-label')).toHaveText('Camion A');
	await expect(page.locator('.js-show-all-filter')).toBeVisible();
	await expect(page.getByTestId('actionable-embed')).toBeVisible();
	await expect(page.getByTestId('task-register')).toBeVisible();
	await expect(page.locator('.substep-card-link[href]')).toHaveCount(0);
});

test('Can start deep link soft-lands on timeline with focus', async ({ page }) => {
	await stubOrgApis(page);
	await page.goto(`${homePath}/lot_processing/new/weigh`);
	await expect(page).toHaveURL(new RegExp(`${homePath}\\?task=`));
	await expect(page.getByTestId('org-timeline')).toBeVisible();
	await expect(page.getByTestId('task-weigh')).toBeVisible();
});

test('act-now deep link soft-lands on timeline embed', async ({ page }) => {
	await stubOrgApis(page);
	await page.goto(`${homePath}/intake/${instance}/register`);
	await expect(page).toHaveURL(new RegExp(`${homePath}\\?task=intake%2F${instance}%2Fregister`));
	await expect(page.getByTestId('org-timeline')).toBeVisible();
	await expect(page.getByTestId('task-register')).toBeVisible();
	await expect(page.getByTestId('embedded-task-panel')).toBeVisible();
});

test('upcoming Task shows blockedReason on timeline', async ({ page }) => {
	await stubOrgApis(page);
	await page.goto(`${homePath}/intake/${instance}/palletWeight`);
	await expect(page).toHaveURL(new RegExp(`${homePath}\\?task=`));
	await expect(page.getByTestId('org-timeline')).toBeVisible();
	await expect(page.getByTestId('task-blocked-reason')).toHaveText(
		'Linea occupata: lotto L2 (camion T-B)'
	);
});

test('unauthorized Task URL redirects to instance timeline', async ({ page }) => {
	await stubOrgApis(page);
	// active (other role) → not upcoming → redirect home → SPA timeline
	const loadOtherRole = {
		...homeLoad,
		worklist: {
			jobs: [
				{
					...homeLoad.worklist.jobs[0]!,
					instances: [
						{
							id: instance,
							label: 'Camion A',
							tasks: { register: 'done', palletWeight: 'active' }
						}
					]
				}
			]
		}
	};
	await page.unroute('**/api/org/domain**');
	await page.route('**/api/org/domain**', async (route) => {
		await route.fulfill({
			status: 200,
			contentType: 'application/json',
			body: JSON.stringify(loadOtherRole)
		});
	});
	await page.goto(`${homePath}/intake/${instance}/palletWeight`);
	await expect(page).toHaveURL(new RegExp(`${homePath}(\\?|$)`));
	await expect(page).not.toHaveURL(/palletWeight/);
	await expect(page.getByTestId('org-timeline')).toBeVisible();
});

test('unknown Task instance redirects to instance timeline', async ({ page }) => {
	await stubOrgApis(page);
	await page.goto(`${homePath}/intake/missing/register`);
	await expect(page).toHaveURL(new RegExp(`${homePath}(\\?|$)`));
	await expect(page).not.toHaveURL(/missing/);
	await expect(page.getByTestId('org-timeline')).toBeVisible();
});

test('Play route shows timeline accordion and start embed', async ({ page }) => {
	await stubOrgApis(page);
	await page.goto(playPath);
	await expect(page.getByTestId('org-timeline')).toBeVisible();
	await expect(page.getByTestId('org-timeline')).toHaveAttribute('data-board-route', 'boot');
	await expect(page.getByTestId('board-chrome')).toBeVisible();
	await expect(page.getByTestId('board-chrome-stream')).toHaveText('Riciclo');
	await expect(page.getByTestId('board-chrome-label')).toHaveCount(0);
	const back = page.getByTestId('board-chrome-back');
	await expect(back).toHaveAttribute('href', `/my/streams/org-${stream}/`);
	await expect(back).toHaveAttribute('rel', 'external');
	await expect(back).toHaveAttribute('target', '_self');
	await expect(page.locator('.stream-timeline-step')).toBeVisible();
	await expect(page.getByTestId('actionable-embed')).toBeVisible();
	await expect(page.getByTestId('embedded-task-panel')).toBeVisible();
	await expect(page.getByTestId('task-register')).toBeVisible();
	await expect(page.getByTestId('play-embed')).toHaveCount(0);
});

test('Preview route shows locked forms, no chrome, no Commit', async ({ page }) => {
	await stubOrgApis(page);
	await page.goto(previewPath);
	await expect(page.getByTestId('org-timeline')).toBeVisible();
	await expect(page.getByTestId('org-timeline')).toHaveAttribute('data-board-route', 'preview');
	await expect(page.getByTestId('org-timeline')).toHaveAttribute('data-board-preview', '1');
	// Live board uses pb-[80dvh] scroll pad; preview must not inherit that empty region.
	await expect(page.locator('.stream-timeline-list')).toHaveCSS('padding-bottom', '0px');
	// Preview inset: page pb-4 only (dialog --space-4); sticky chrome flush to iframe top.
	await expect(page.getByTestId('org-timeline')).toHaveCSS('padding-bottom', '16px');
	await expect(page.getByTestId('board-chrome')).toHaveCSS('position', 'sticky');
	await expect(page.getByTestId('board-chrome')).toHaveCSS('padding-top', '0px');
	await expect(page.getByTestId('org-nav')).toHaveCount(0);
	await expect(page.getByTestId('nav-scan')).toHaveCount(0);
	await expect(page.getByTestId('board-chrome-back')).toHaveCount(0);
	await expect(page.getByTestId('board-chrome-stream')).toHaveCount(0);
	await expect(page.locator('.stream-timeline-step')).toHaveCount(2);
	await expect(page.locator('.stream-timeline-row')).toHaveCount(0);
	// Stub sends expanded:false; preview opens step nests, keeps leaf bodies closed.
	await expect(page.locator('.stream-timeline-step[data-state=open]')).toHaveCount(2);
	const embeds = page.getByTestId('actionable-embed');
	await expect(embeds).toHaveCount(2);
	await expect(embeds.nth(0)).toHaveAttribute('data-state', 'closed');
	await expect(embeds.nth(1)).toHaveAttribute('data-state', 'closed');

	await embeds.first().getByRole('button').click();
	await expect(embeds.nth(0)).toHaveAttribute('data-state', 'open');
	await expect(embeds.nth(1)).toHaveAttribute('data-state', 'closed');
	const openPanel = embeds.nth(0).getByTestId('embedded-task-panel');
	await expect(openPanel).toHaveAttribute('data-preview-locked', '1');
	await expect(embeds.nth(0).getByTestId('embed-form-pane')).toBeVisible();
	await expect(embeds.nth(0).getByTestId('task-register')).toBeVisible();
	await expect(embeds.nth(0).getByRole('textbox', { name: 'Nota' })).toBeVisible();
	await expect(embeds.nth(0).locator('form button[type=submit]')).toHaveCount(0);

	await page.getByTestId('collapse-all').click();
	await expect(embeds.nth(0)).toHaveAttribute('data-state', 'closed');
	await expect(embeds.nth(1)).toHaveAttribute('data-state', 'closed');
});

test('Play Commit soft-navs to instance timeline without task route', async ({ page }) => {
	await stubOrgApis(page);
	let taskFormHits = 0;
	await page.unroute('**/api/org/task-form**');
	await page.route('**/api/org/task-form**', async (route) => {
		taskFormHits += 1;
		const url = new URL(route.request().url());
		const taskId = url.searchParams.get('taskId') ?? 'register';
		await route.fulfill({
			status: 200,
			contentType: 'application/json',
			body: JSON.stringify({
				...registerBundle,
				jobId: url.searchParams.get('jobId') ?? 'intake',
				taskId,
				jobInstanceId: '',
				title: taskId === 'register' ? 'Registrazione' : taskId
			})
		});
	});
	await page.route('**/api/org/commit**', async (route) => {
		await route.fulfill({
			status: 200,
			contentType: 'application/json',
			body: JSON.stringify({
				ok: true,
				jobInstanceId: instance,
				navigation: 'home',
				continueNavigation: null,
				nextTaskFormBundle: null,
				httpLinks: [],
				httpErrors: [],
				worklist: homeLoad.worklist
			})
		});
	});
	await page.goto(playPath);
	await expect(page.getByTestId('org-timeline')).toHaveAttribute('data-board-route', 'boot');
	await expect(page.getByTestId('actionable-embed')).toBeVisible();
	await expect(page.getByTestId('task-register')).toBeVisible();
	const hitsBefore = taskFormHits;
	await page.locator('form button[type=submit]').click();
	await expect(page).toHaveURL(new RegExp(`/app/${stream}/i/${instance}`));
	await expect(page.getByTestId('org-timeline')).toBeVisible();
	await expect(page.getByTestId('org-timeline')).toHaveAttribute('data-board-route', 'instance');
	await expect(page.getByTestId('actionable-embed')).toBeVisible();
	// Soft-nav must not bounce through a dedicated task route.
	await expect(page).not.toHaveURL(new RegExp(`/i/${instance}/intake/`));
	expect(taskFormHits).toBeGreaterThanOrEqual(hitsBefore);
});

test('start Task seed.* is stripped from the URL', async ({ page }) => {
	await stubOrgApis(page);
	// Provisional start needs Worklist canStart (intake is suppressed on the instance route).
	await page.goto(`${homePath}/lot_processing/new/weigh?seed.lotId=L-wait&keep=1`);
	await expect(page.getByTestId('org-timeline')).toBeVisible();
	await expect(page).toHaveURL(
		new RegExp(`/app/${stream}/i/${instance}\\?.*task=lot_processing%2Fnew%2Fweigh`)
	);
	expect(page.url()).not.toContain('seed.lotId');
	expect(page.url()).toContain('keep=1');
});

test('a refused Commit brings its message into view on a phone', async ({ page }) => {
	await page.setViewportSize({ width: 375, height: 667 });
	await stubOrgApis(page);
	const rows = Object.fromEntries(
		Array.from({ length: 12 }, (_, i) => [`f${i}`, { type: 'string', title: `Campo ${i}` }])
	);
	await page.unroute('**/api/org/task-form**');
	await page.route('**/api/org/task-form**', (route) =>
		route.fulfill({
			json: {
				...registerBundle,
				jobInstanceId: instance,
				schema: { type: 'object', properties: rows }
			}
		})
	);
	await page.route('**/api/org/commit**', (route) =>
		route.fulfill({ status: 403, body: 'forbidden' })
	);
	await page.goto(homePath);
	const submit = page.locator('form button[type=submit]');
	await submit.scrollIntoViewIfNeeded();
	await expect(page.getByTestId('board-chrome-label')).not.toBeInViewport();
	await submit.click();
	await expect(page.getByRole('alert')).toContainText('forbidden');
	await expect(page.getByTestId('org-commit-error')).toBeInViewport({ ratio: 1 });
});

test('an upload goes on when the scope tab changes', async ({ page }) => {
	await stubOrgApis(page);
	const value = {
		type: 'object',
		title: 'Foto',
		properties: { fileId: { type: 'string' } },
		anyOf: [true]
	};
	await page.unroute('**/api/org/task-form**');
	await page.route('**/api/org/task-form**', (route) =>
		route.fulfill({
			json: {
				...registerBundle,
				jobInstanceId: instance,
				schema: { type: 'object', properties: { kind: { type: 'string' }, photo: value } },
				uiSchema: {
					photo: {
						'ui:components': { anyOfField: 'fileUploadField' },
						'ui:options': { fileUpload: { field: 'photo', many: false } }
					}
				},
				scope: {
					field: 'kind',
					options: [
						{ key: 'a', label: 'A' },
						{ key: 'b', label: 'B' }
					]
				}
			}
		})
	);
	let finish = () => {};
	const held = new Promise<void>((resolve) => (finish = resolve));
	await page.route('**/api/org/files**', async (route) => {
		await held;
		await route.fulfill({
			status: 201,
			json: { fileId: 'f1', name: 'a.jpg', type: 'image/jpeg', size: 3, sha256: 'ab' }
		});
	});
	await page.goto(homePath);
	await page
		.locator('input[type=file]')
		.first()
		.setInputFiles({ name: 'a.jpg', mimeType: 'image/jpeg', buffer: Buffer.from('abc') });
	await expect(page.getByTestId('file-upload-row')).toContainText('a.jpg');
	await page.locator('[data-scope-key=b]').click();
	await expect(page).toHaveURL(/scope=b/);
	await expect(page.getByTestId('file-upload-row').getByRole('progressbar')).toBeVisible();

	await page.locator('form button[type=submit]').click();
	await expect(page.getByTestId('task-submit-waits')).toBeVisible();
	finish();
	await expect(page.getByTestId('file-upload-file')).toContainText('a.jpg');
	await expect(page.getByTestId('task-submit-waits')).toHaveCount(0);
});

test('a refused form says what is missing, and each error goes once its field is answered', async ({
	page
}) => {
	await stubOrgApis(page);
	const text = { type: 'string' };
	const file = {
		type: 'object',
		title: 'Foto',
		required: ['fileId'],
		properties: { fileId: text, name: text },
		anyOf: [true]
	};
	await page.unroute('**/api/org/task-form**');
	await page.route('**/api/org/task-form**', (route) =>
		route.fulfill({
			json: {
				...registerBundle,
				jobInstanceId: instance,
				schema: {
					type: 'object',
					required: ['checks', 'done', 'photo'],
					properties: {
						checks: {
							type: 'array',
							title: 'Controlli',
							uniqueItems: true,
							items: { ...text, enum: ['Trovato', 'Firmato'] }
						},
						done: { type: 'boolean', title: 'Fatto' },
						photo: file
					}
				},
				uiSchema: {
					photo: {
						'ui:components': { anyOfField: 'fileUploadField' },
						'ui:options': { fileUpload: { field: 'photo', many: false } }
					}
				}
			}
		})
	);
	await page.route('**/api/org/files**', (route) =>
		route.fulfill({
			status: 201,
			json: { fileId: 'f1', name: 'a.jpg', type: 'image/jpeg', size: 3, sha256: 'ab' }
		})
	);
	let sent: unknown;
	await page.route('**/api/org/commit**', (route) => {
		sent = route.request().postDataJSON();
		return route.fulfill({ status: 403, body: 'forbidden' });
	});
	await page.goto(homePath);
	const submit = page.locator('form button[type=submit]');
	const summary = page.getByTestId('task-submit-error');
	const onFields = page.locator('form [data-slot=field-error]');
	await submit.click();
	for (const title of ['Controlli', 'Fatto', 'Foto']) {
		await expect(summary).toContainText(`${title}: This field is required.`);
	}
	await expect(onFields).toHaveText(Array(3).fill('This field is required.'));

	await page
		.getByRole('group', { name: 'Controlli (required)' })
		.getByRole('checkbox', { name: 'Firmato' })
		.click();
	await expect(onFields).toHaveCount(2);
	await page.getByRole('radiogroup', { name: 'Fatto' }).getByRole('radio', { name: 'No' }).click();
	await expect(summary.getByRole('listitem')).toHaveText(['Foto: This field is required.']);
	await page
		.locator('input[type=file]')
		.first()
		.setInputFiles({ name: 'a.jpg', mimeType: 'image/jpeg', buffer: Buffer.from('abc') });
	await expect(summary).toHaveCount(0);
	await expect(onFields).toHaveCount(0);
	expect(sent).toBeUndefined();
	await submit.click();
	await expect
		.poll(() => sent)
		.toMatchObject({ value: { checks: ['Firmato'], done: false, photo: { fileId: 'f1' } } });
});

test('a multi-choice can be emptied again where the Config allows it', async ({ page }) => {
	await stubOrgApis(page);
	const boxes = (title: string, more = {}) => ({
		type: 'array',
		title,
		uniqueItems: true,
		items: { type: 'string', enum: [`${title} 1`, `${title} 2`] },
		...more
	});
	await page.unroute('**/api/org/task-form**');
	await page.route('**/api/org/task-form**', (route) =>
		route.fulfill({
			json: {
				...registerBundle,
				jobInstanceId: instance,
				schema: {
					type: 'object',
					required: ['any', 'some'],
					properties: {
						any: boxes('Any', { minItems: 0 }),
						some: boxes('Some'),
						optional: boxes('Optional', { minItems: 1 }),
						site: { type: 'object', required: ['inside'], properties: { inside: boxes('Inside') } }
					}
				},
				uiSchema: {}
			}
		})
	);
	let sent: { value: Record<string, unknown> } | undefined;
	await page.route('**/api/org/commit**', (route) => {
		sent = route.request().postDataJSON();
		return route.fulfill({ status: 403, body: 'forbidden' });
	});
	await page.goto(homePath);
	for (const title of ['Any', 'Some', 'Optional', 'Inside']) {
		const box = page.getByRole('checkbox', { name: `${title} 1` });
		await box.click();
		await expect(box).toBeChecked();
		await box.click();
		await expect(box).not.toBeChecked();
	}
	const submit = page.locator('form button[type=submit]');
	await submit.click();
	await expect(page.getByTestId('task-submit-error').getByRole('listitem')).toHaveText([
		'Some: This field is required.'
	]);
	await page.getByRole('checkbox', { name: 'Some 2' }).click();
	await submit.click();
	await expect.poll(() => sent?.value).toEqual({ any: [], some: ['Some 2'] });
});

/** A phone with a form of one file and many fields, whose uploads never end. */
async function openLongForm(page: Page, fields: number, type: string, required = false) {
	await page.setViewportSize({ width: 375, height: 667 });
	await stubOrgApis(page);
	const rows = Object.fromEntries(
		Array.from({ length: fields }, (_, i) => [`f${i}`, { type, title: `Campo ${i}` }])
	);
	await page.unroute('**/api/org/task-form**');
	await page.route('**/api/org/task-form**', (route) =>
		route.fulfill({
			json: {
				...registerBundle,
				jobInstanceId: instance,
				schema: {
					type: 'object',
					required: required ? Object.keys(rows) : [],
					properties: {
						photo: {
							type: 'object',
							title: 'Foto',
							properties: { fileId: { type: 'string' } },
							anyOf: [true]
						},
						...rows
					}
				},
				uiSchema: {
					photo: {
						'ui:components': { anyOfField: 'fileUploadField' },
						'ui:options': { fileUpload: { field: 'photo', many: false } }
					}
				}
			}
		})
	);
	await page.route('**/api/org/files**', () => {});
	await page.goto(homePath);
	return () =>
		page
			.locator('input[type=file]')
			.first()
			.setInputFiles({ name: 'a.jpg', mimeType: 'image/jpeg', buffer: Buffer.from('abc') });
}

test('a held submit shows its message on a phone, on every press', async ({ page }) => {
	const chooseFile = await openLongForm(page, 12, 'string');
	await chooseFile();
	const lastField = page.getByRole('textbox', { name: 'Campo 11' });
	const waits = page.getByTestId('task-submit-waits');
	for (let press = 0; press < 2; press++) {
		await page.getByRole('textbox', { name: 'Campo 0', exact: true }).scrollIntoViewIfNeeded();
		await lastField.evaluate((el) => {
			const { bottom } = el.getBoundingClientRect();
			window.scrollBy({ top: bottom - innerHeight + 4, behavior: 'instant' });
		});
		await lastField.press('Enter');
		await expect(waits).toBeInViewport({ ratio: 1 });
	}
});

test('a held submit shows its message, not the errors of an earlier press', async ({ page }) => {
	const chooseFile = await openLongForm(page, 40, 'boolean', true);
	const submit = page.locator('form button[type=submit]');
	await submit.click();
	await expect(page.getByTestId('task-submit-error').getByRole('listitem')).toHaveCount(40);
	await chooseFile();
	await submit.click();
	const waits = page.getByTestId('task-submit-waits');
	await expect(waits).toBeVisible();
	// Behind the bars that stick to the top it would count as in the viewport.
	const seen = await waits.evaluate((el) => {
		const { left, top, height } = el.getBoundingClientRect();
		return el.contains(document.elementFromPoint(left + 1, top + height / 2));
	});
	expect(seen).toBe(true);
});

test('a recap with files fits a phone', async ({ page }) => {
	await page.setViewportSize({ width: 375, height: 667 });
	await stubOrgApis(page);
	const file = {
		fileId: 'f1',
		name: `${'fotografia_dell_imballaggio_'.repeat(4)}0001.jpg`,
		type: 'image/jpeg',
		size: 3,
		sha256: 'ab'
	};
	const done = structuredClone(timelineStub);
	Object.assign(done.steps[0].substeps[0], {
		status: 'done',
		statusLabel: 'done',
		orgActionable: false,
		submissions: [{ submissionId: 's1', timestamp: '2026-12-22T06:50:00Z', userName: 'Ada' }]
	});
	await page.unroute('**/api/org/timeline**');
	await page.route('**/api/org/timeline**', (route) => route.fulfill({ json: done }));
	await page.route('**/api/org/task-recap**', (route) =>
		route.fulfill({
			json: {
				mode: 'submission',
				columns: [
					{ key: 'photo', title: 'Foto' },
					{ key: 'panels', title: 'Pannelli' }
				],
				rows: [
					{
						key: 's1',
						cells: { photo: file, panels: [{ id: 'P1', thermography: file }] },
						submissionId: 's1',
						timestamp: '2026-12-22T06:50:00Z',
						userId: 'u1',
						userName: 'Ada'
					}
				]
			}
		})
	);
	await page.goto(homePath);
	await page.getByRole('checkbox', { name: 'Show all' }).click();
	await page.getByText('Registrazione').first().click();
	const links = page.getByTestId('recap-file');
	await expect(links).toHaveCount(2);
	for (const link of await links.all()) {
		await link.scrollIntoViewIfNeeded();
		await expect(link).toBeInViewport({ ratio: 1 });
	}
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(375);
	expect(await page.evaluate(() => scrollX)).toBe(0);
});

import * as m from '#lib/paraglide/messages.js';

import type { HttpLinkItem } from './commit-port.js';
import { parseHttpLinkItem } from './parse-http-link-item.js';
import { isPaletteName } from './palette/palette-name.js';
import { appendStreamScope, orgFromPageSearch } from './stream-scope.js';
import {
	TaskRecapError,
	type TaskRecapCol,
	type TaskRecapScope,
	type TaskRecapScopeOption,
	type TaskRecapPort,
	type TaskRecapRequest,
	type TaskRecapRow,
	type TaskRecapTable
} from './task-recap-port.js';

export type HttpTaskRecapPortOptions = {
	fetch?: typeof fetch;
	/** Origin prefix; empty = same-origin (Go hosts `/app` + `/api/org/…`). */
	baseUrl?: string;
	/** Override page search for PA `org=` (tests / non-DOM). Default: window.location.search. */
	pageSearch?: string | URLSearchParams;
};

function taskRecapUrl(
	base: string,
	req: TaskRecapRequest,
	pageSearch?: string | URLSearchParams
): string {
	const params = appendStreamScope(
		new URLSearchParams({
			jobId: req.jobId,
			taskId: req.taskId,
			jobInstanceId: req.jobInstanceId
		}),
		{ stream: req.stream, instance: req.instance, org: orgFromPageSearch(pageSearch) }
	);
	if (req.offset !== undefined) {
		params.set('offset', String(req.offset));
	}
	if (req.scope !== undefined) {
		params.set('scope', req.scope);
	}
	return `${base}/api/org/task-recap?${params}`;
}

function nonNegativeInt(raw: unknown): number | null {
	return typeof raw === 'number' && Number.isInteger(raw) && raw >= 0 ? raw : null;
}

function parseColumns(raw: unknown): TaskRecapCol[] {
	if (!Array.isArray(raw)) return [];
	const cols: TaskRecapCol[] = [];
	for (const item of raw) {
		if (!item || typeof item !== 'object' || Array.isArray(item)) continue;
		const body = item as Record<string, unknown>;
		const key = typeof body.key === 'string' ? body.key : '';
		if (!key) continue;
		const title = typeof body.title === 'string' && body.title.trim() !== '' ? body.title : key;
		const titles = parseTitles(body.titles);
		cols.push({
			key,
			title,
			...(body.format === 'check' ? { format: 'check' as const } : {}),
			...(titles ? { titles } : {}),
			...(Array.isArray(body.order)
				? { order: body.order.filter((path) => typeof path === 'string') }
				: {})
		});
	}
	return cols;
}

function parseTitles(raw: unknown): Record<string, string> | undefined {
	if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return undefined;
	const titles = Object.entries(raw).filter(
		(entry): entry is [string, string] => typeof entry[1] === 'string' && entry[1].trim() !== ''
	);
	return titles.length > 0 ? Object.fromEntries(titles) : undefined;
}

function parseLinks(raw: unknown): HttpLinkItem[] | undefined {
	if (!Array.isArray(raw) || raw.length === 0) return undefined;
	const links: HttpLinkItem[] = [];
	for (const item of raw) {
		const parsed = parseHttpLinkItem(item);
		if (parsed) links.push(parsed);
	}
	return links.length > 0 ? links : undefined;
}

function parseRow(raw: unknown): TaskRecapRow {
	if (!raw || typeof raw !== 'object' || Array.isArray(raw)) {
		throw new TaskRecapError(m.invalid_task_recap_body(), 500);
	}
	const body = raw as Record<string, unknown>;
	const cells =
		body.cells && typeof body.cells === 'object' && !Array.isArray(body.cells)
			? (body.cells as Record<string, unknown>)
			: {};
	return {
		key: typeof body.key === 'string' ? body.key : '',
		cells,
		submissionId: typeof body.submissionId === 'string' ? body.submissionId : '',
		timestamp: typeof body.timestamp === 'string' ? body.timestamp : '',
		userId: typeof body.userId === 'string' ? body.userId : '',
		userName: typeof body.userName === 'string' ? body.userName : '',
		...(typeof body.roleName === 'string' && body.roleName ? { roleName: body.roleName } : {}),
		links: parseLinks(body.links)
	};
}

function parseTaskRecapTable(raw: unknown): TaskRecapTable {
	if (!raw || typeof raw !== 'object' || Array.isArray(raw)) {
		throw new TaskRecapError(m.invalid_task_recap_body(), 500);
	}
	const body = raw as Record<string, unknown>;
	const mode = body.mode === 'entity' || body.mode === 'submission' ? body.mode : null;
	if (!mode) {
		throw new TaskRecapError(m.invalid_task_recap_body(), 500);
	}
	const rowsRaw = Array.isArray(body.rows) ? body.rows : null;
	if (!rowsRaw) {
		throw new TaskRecapError(m.invalid_task_recap_body(), 500);
	}
	const rows = rowsRaw.map(parseRow);
	const scope = parseScope(body.scope);
	return {
		mode,
		...(scope ? { scope } : {}),
		columns: parseColumns(body.columns),
		rows,
		total: nonNegativeInt(body.total) ?? rows.length,
		offset: nonNegativeInt(body.offset) ?? 0,
		limit: nonNegativeInt(body.limit) ?? rows.length
	};
}

function parseScope(raw: unknown): TaskRecapScope | undefined {
	if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return undefined;
	const body = raw as Record<string, unknown>;
	if (typeof body.field !== 'string' || body.field === '' || !Array.isArray(body.options)) {
		return undefined;
	}
	const options: TaskRecapScopeOption[] = [];
	for (const item of body.options) {
		if (!item || typeof item !== 'object' || Array.isArray(item)) continue;
		const opt = item as Record<string, unknown>;
		if (typeof opt.key !== 'string' || opt.key === '') continue;
		const label = typeof opt.label === 'string' && opt.label.trim() !== '' ? opt.label : opt.key;
		const count = nonNegativeInt(opt.count) ?? 0;
		const rawPalette = typeof opt.palette === 'string' ? opt.palette.trim() : '';
		options.push(
			isPaletteName(rawPalette)
				? { key: opt.key, label, count, palette: rawPalette }
				: { key: opt.key, label, count }
		);
	}
	if (options.length === 0) return undefined;
	return {
		field: body.field,
		active: typeof body.active === 'string' ? body.active : '',
		options
	};
}

export function createHttpTaskRecapPort(options: HttpTaskRecapPortOptions = {}): TaskRecapPort {
	const fetchFn = options.fetch ?? fetch;
	const base = options.baseUrl ?? '';

	return {
		async fetch(req) {
			const res = await fetchFn(taskRecapUrl(base, req, options.pageSearch), {
				method: 'GET',
				credentials: 'include',
				headers: { Accept: 'application/json' },
				cache: 'no-store'
			});
			if (!res.ok) {
				const detail = (await res.text().catch(() => '')).trim();
				throw new TaskRecapError(
					detail || m.org_task_recap_failed({ status: res.status }),
					res.status
				);
			}
			return parseTaskRecapTable(await res.json());
		}
	};
}

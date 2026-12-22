import {
	CommitDomainError,
	type CommitDomainPort,
	type CommitNavigation,
	type CommitResult,
	type ContinueNavigation,
	type HttpLinkItem,
	type RefusalDetails,
	type SchemaRefusalField
} from './commit-port.js';
import { parseHttpLinkItem } from './parse-http-link-item.js';
import { refusalText } from './refusal-text.js';
import { streamScopeQuery } from './stream-scope.js';
import { emptyWorklist, type TaskFormBundle, type Worklist } from './types.js';

export type HttpCommitDomainPortOptions = {
	fetch?: typeof fetch;
	/** Origin prefix; empty = same-origin (Go hosts `/app` + `/api/org/…`). */
	baseUrl?: string;
};

/** Keep finite taskId→N maps; drop empty / non-object (mirrors Go omitempty). */
export function parseSubmissionCounts(raw: unknown): Record<string, number> | undefined {
	if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return undefined;
	const out: Record<string, number> = {};
	for (const [taskId, n] of Object.entries(raw as Record<string, unknown>)) {
		if (typeof n === 'number' && Number.isFinite(n)) out[taskId] = n;
	}
	return Object.keys(out).length > 0 ? out : undefined;
}

function withSubmissionCounts<T extends { submissionCounts?: Record<string, number> }>(
	row: T,
	rawCounts: unknown
): T {
	const counts = parseSubmissionCounts(rawCounts);
	if (!counts) {
		if ('submissionCounts' in row) {
			const { submissionCounts: _drop, ...rest } = row;
			return rest as T;
		}
		return row;
	}
	return { ...row, submissionCounts: counts };
}

function parseWorklist(raw: unknown): Worklist {
	if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return emptyWorklist();
	const jobs = (raw as { jobs?: unknown }).jobs;
	if (!Array.isArray(jobs)) return emptyWorklist();
	return {
		jobs: (jobs as Worklist['jobs']).map((job) => ({
			...job,
			instances: (job.instances ?? []).map((inst) =>
				withSubmissionCounts(inst, inst.submissionCounts)
			)
		}))
	};
}

function parseOptionalTaskFormBundle(raw: unknown): TaskFormBundle | null {
	if (raw == null || typeof raw !== 'object' || Array.isArray(raw)) return null;
	return raw as TaskFormBundle;
}

function parseCommitNavigation(raw: unknown): CommitNavigation {
	if (raw === 'stay' || raw === 'task' || raw === 'home') {
		return raw;
	}
	// Legacy wire overview → home (ADR-0006 hard cut).
	if (raw === 'overview') return 'home';
	return 'home';
}

function parseContinueNavigation(raw: unknown): ContinueNavigation | null {
	if (raw === 'task' || raw === 'home') return raw;
	// Legacy wire overview → home.
	if (raw === 'overview') return 'home';
	return null;
}

/** Normalize Commit JSON so SPA always sees an array for links. */
export function parseCommitResult(raw: unknown): CommitResult {
	const body = raw as CommitResult;
	const linksRaw = Array.isArray((raw as { links?: unknown })?.links)
		? (raw as { links: unknown[] }).links
		: [];
	const links: HttpLinkItem[] = [];
	for (const item of linksRaw) {
		const parsed = parseHttpLinkItem(item);
		if (parsed) links.push(parsed);
	}
	const nextBundle = parseOptionalTaskFormBundle(
		(raw as { nextTaskFormBundle?: unknown })?.nextTaskFormBundle
	);
	const navigation = parseCommitNavigation((raw as { navigation?: unknown })?.navigation);
	const continueNavigation =
		navigation === 'stay'
			? parseContinueNavigation((raw as { continueNavigation?: unknown })?.continueNavigation)
			: null;
	const { submissionId: submissionRaw, revision: revisionRaw, ...rest } = body;
	const submissionId =
		typeof submissionRaw === 'string' && submissionRaw.trim() !== '' ? submissionRaw : undefined;
	const revision =
		typeof revisionRaw === 'number' && Number.isInteger(revisionRaw) && revisionRaw >= 0
			? revisionRaw
			: undefined;
	return {
		...rest,
		worklist: parseWorklist((raw as { worklist?: unknown })?.worklist),
		navigation,
		continueNavigation,
		nextTaskFormBundle: nextBundle,
		links,
		...(submissionId !== undefined ? { submissionId } : {}),
		...(revision !== undefined ? { revision } : {})
	};
}

const isObject = (raw: unknown): raw is Record<string, unknown> =>
	raw !== null && typeof raw === 'object' && !Array.isArray(raw);

const isPosition = (raw: unknown, from: number): raw is number =>
	Number.isInteger(raw) && (raw as number) >= from;

function parseSchemaField(raw: unknown): SchemaRefusalField | null {
	if (!isObject(raw)) return null;
	const { path, keyword, params } = raw;
	if (typeof keyword !== 'string' || !Array.isArray(path)) return null;
	if (!path.every((step) => typeof step === 'string' || isPosition(step, 0))) return null;
	return { path, keyword, params: isObject(params) ? params : {} };
}

/** Keeps what places a refusal in the form only in the shape the form can follow. */
function parseDetails({ fields, field, row, ...rest }: Record<string, unknown>): RefusalDetails {
	const details = rest as RefusalDetails;
	if (Array.isArray(fields)) {
		details.fields = fields.map(parseSchemaField).filter((parsed) => parsed !== null);
	}
	if (Array.isArray(field) && field.every((name) => typeof name === 'string')) {
		details.field = field;
	}
	if (Array.isArray(row) && row.every((n) => isPosition(n, 1))) details.row = row;
	return details;
}

// The session gate and proxies answer in plain text.
const CODE_BY_STATUS: Record<number, string> = {
	401: 'signed-out',
	403: 'forbidden',
	413: 'request-too-large'
};

async function refusal(res: Response): Promise<CommitDomainError> {
	const text = (await res.text().catch(() => '')).trim();
	let body: Record<string, unknown> = {};
	try {
		const parsed: unknown = JSON.parse(text);
		if (parsed !== null && typeof parsed === 'object') body = parsed as Record<string, unknown>;
	} catch {
		// Plain text.
	}
	const { code, message: _inEnglish, ...details } = body;
	const known = typeof code === 'string';
	return refused(
		res.status,
		known ? code : (CODE_BY_STATUS[res.status] ?? 'failed'),
		known ? parseDetails(details) : {}
	);
}

function refused(status: number, code: string, details: RefusalDetails = {}): CommitDomainError {
	return new CommitDomainError(refusalText(code, details), status, code, details);
}

export function createHttpCommitDomainPort(
	options: HttpCommitDomainPortOptions = {}
): CommitDomainPort {
	const fetchFn = options.fetch ?? fetch;
	const base = options.baseUrl ?? '';

	return {
		async commit(req) {
			const qs = streamScopeQuery({
				stream: req.stream,
				instance: req.instance
			});
			const res = await fetchFn(`${base}/api/org/commit?${qs}`, {
				method: 'POST',
				credentials: 'include',
				headers: {
					Accept: 'application/json',
					'Content-Type': 'application/json'
				},
				cache: 'no-store',
				body: JSON.stringify({
					taskPath: req.taskPath,
					jobInstanceId: req.jobInstanceId,
					value: req.value,
					mint: req.mint ?? { kind: 'none' },
					role: req.role
				})
			}).catch(() => {
				throw refused(0, 'connection');
			});
			if (!res.ok) throw await refusal(res);
			// Cut off here, the work is stored: only the person can find that out, by looking.
			const body: unknown = await res.json().catch(() => {
				throw refused(res.status, 'connection');
			});
			return parseCommitResult(body);
		}
	};
}

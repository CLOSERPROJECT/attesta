import type { TaskFormBundle } from './form/task-form-bundle.js';
import type { StreamScope } from './stream-scope.js';

export type TaskFormRequest = StreamScope & {
	jobId: string;
	taskId: string;
	/** Empty / omitted = provisional start; wire may also send `new`. */
	jobInstanceId?: string;
	/**
	 * `?seed.<field>=` for provisional form projection seed scope
	 * (`projectionSeedScopeId`; distinct from Commit `jobInstanceId`).
	 */
	seed?: Record<string, string>;
};

export type TaskFormPort = {
	fetch(req: TaskFormRequest): Promise<TaskFormBundle>;
	/**
	 * POST draft → server-peeked `$next.<kind>` map (ADR-0021: does not reserve).
	 * `undefined` only when the response omits `numbering` (no `$next` chrome);
	 * an empty object means chrome exists but peeks resolved nothing.
	 */
	peekNumbering(
		req: TaskFormRequest,
		draft: Record<string, unknown>
	): Promise<Record<string, number> | undefined>;
};

export class TaskFormError extends Error {
	readonly status: number;

	constructor(message: string, status: number) {
		super(message);
		this.name = 'TaskFormError';
		this.status = status;
	}
}

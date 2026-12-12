import type { TimelineView } from './types.js';

export class TimelineLoadError extends Error {
	readonly status: number;

	constructor(message: string, status: number) {
		super(message);
		this.name = 'TimelineLoadError';
		this.status = status;
	}
}

/** Load query: stream alone (boot), stream+preview (locked blueprint), or stream+instance. */
export type TimelineLoadQuery =
	| { stream: string; preview?: boolean; org?: string }
	| { stream: string; instance: string; org?: string };

export type TimelinePort = {
	load(query: TimelineLoadQuery): Promise<TimelineView>;
};

import * as m from '#lib/paraglide/messages.js';

export type StreamStatusLabelOpts = {
	doneByMe?: boolean;
};

/** Paraglide label for Org Task status codes on timeline nests/substeps (ADR-0013, ADR-0018). */
export function streamStatusLabel(status: string, opts?: StreamStatusLabelOpts): string {
	if (opts?.doneByMe && status === 'done') {
		return m.stream_status_done_me();
	}
	switch (status) {
		case 'todo':
			return m.stream_status_todo();
		case 'active':
			return m.stream_status_active();
		case 'upcoming':
			return m.stream_status_upcoming();
		case 'idle':
			return m.stream_status_idle();
		case 'done':
			return m.stream_status_done();
		default:
			return status;
	}
}

/** Nest/step/row chip: timeline chrome may suppress all nest chips (done archive). */
export function nestStatusChipVisible(
	status: string | undefined | null,
	opts: { nestStatusChips: boolean }
): boolean {
	return !!opts.nestStatusChips && !!status;
}

import * as m from '#lib/paraglide/messages.js';

export type StreamStatusLabelOpts = {
	doneByMe?: boolean;
};

/** Paraglide label for timeline nest/substep status codes (ADR-0013). */
export function streamStatusLabel(status: string, opts?: StreamStatusLabelOpts): string {
	if (opts?.doneByMe && status === 'done') {
		return m.stream_status_done_me();
	}
	switch (status) {
		case 'available':
			return m.stream_status_available();
		// pending stays a distinct stream state; GUI chip matches locked (Next / Prossimo).
		case 'pending':
		case 'locked':
			return m.stream_status_locked();
		case 'idle':
			return m.stream_status_idle();
		case 'done':
			return m.stream_status_done();
		case 'terminated':
			return m.stream_status_terminated();
		default:
			return status;
	}
}

/** Nest/step/row chip: board chrome may suppress all nest chips (done archive). */
export function nestStatusChipVisible(
	status: string | undefined | null,
	opts: { nestStatusChips: boolean }
): boolean {
	return !!opts.nestStatusChips && !!status;
}

import * as m from '#lib/paraglide/messages.js';

/** Paraglide label for timeline nest/substep status codes (ADR-0013). */
export function streamStatusLabel(status: string): string {
	switch (status) {
		case 'available':
			return m.stream_status_available();
		case 'pending':
			return m.stream_status_pending();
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

/** Hide Available when the list is already filtered to actionable items. */
export function streamStatusChipVisible(status: string, projectAll: boolean): boolean {
	return !(status === 'available' && !projectAll);
}

/** Nest/step/row chip: board chrome may suppress all nest chips (done archive). */
export function nestStatusChipVisible(
	status: string | undefined | null,
	opts: { nestStatusChips: boolean; projectAll: boolean }
): boolean {
	if (!opts.nestStatusChips || !status) return false;
	return streamStatusChipVisible(status, opts.projectAll);
}

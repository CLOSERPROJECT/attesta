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
		case 'done':
			return m.stream_status_done();
		case 'terminated':
			return m.stream_status_terminated();
		default:
			return status;
	}
}

/** Any non-empty status code gets a chip (including Available in the role filter). */
export function streamStatusChipVisible(status: string): boolean {
	return status.length > 0;
}

/** Nest/step/row chip: board chrome may suppress all nest chips (done archive). */
export function nestStatusChipVisible(
	status: string | undefined | null,
	opts: { nestStatusChips: boolean }
): boolean {
	if (!opts.nestStatusChips || !status) return false;
	return streamStatusChipVisible(status);
}

/** Locked (Worklist unavailable) task rows stay visible but are not navigable (ADR-0005). */
export function timelineTaskNavDisabled(status: string): boolean {
	return status === 'locked';
}

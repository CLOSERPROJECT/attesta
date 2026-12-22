import type { ScanFocus } from '../qr-resolve-apply.js';
import { normalizeTaskAddress } from '../task-address.js';
import type { TimelineModel } from './timeline-model.svelte.js';

/** Open the scanned row once the timeline on screen is its own. */
export function takeScanFocus(
	session: { scanFocus: ScanFocus | null },
	model: Pick<TimelineModel, 'select'>,
	stream: string,
	instance: string
): void {
	const focus = session.scanFocus;
	if (!focus || focus.stream !== stream || focus.instance !== instance) return;
	session.scanFocus = null;
	const address = normalizeTaskAddress({ ...focus, jobInstanceId: '' });
	model.select(address, focus.seed);
}

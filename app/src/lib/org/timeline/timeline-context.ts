import { createContext } from 'svelte';

import type { CommitOutcome } from '../commit-port.js';
import type { TaskAddress } from '../task-address.js';
import type { BootPreviewPresentation } from './boot-preview-presentation.js';
import type { EmbedSeed } from './timeline-embed-open.svelte.js';
import type { TimelineFormEntry } from './timeline-form-cache.svelte.js';
import type { TimelineTaskFocus } from './timeline-url.js';

export type TimelineEmbedApi = {
	getEntry: (addr: TaskAddress) => TimelineFormEntry | undefined;
	focus: TimelineTaskFocus | null;
	isFocused: (addr: TaskAddress) => boolean;
	setFocus: (addr: TaskAddress) => void;
	/** Embed panel open; default closed until focus / Play / user expands. */
	isEmbedOpen: (addr: TaskAddress) => boolean;
	setEmbedOpen: (addr: TaskAddress, open: boolean) => void;
	toggleEmbedOpen: (addr: TaskAddress) => boolean;
	/** Stay Commit confirmation: once-recap / many-recap cue. */
	confirmRecapFor: (addr: TaskAddress) => boolean;
	onCommitted: (
		addr: TaskAddress,
		outcome: CommitOutcome,
		opts?: { submitMany?: boolean; seed?: EmbedSeed }
	) => void;
	acceptStale: (addr: TaskAddress, seed?: EmbedSeed) => Promise<void>;
	formDiscarded: (addr: TaskAddress, seed?: EmbedSeed) => void;
	/** BootPreview nest/leaf/body/lock policy (Play boot/instance = inactive). */
	presentation: BootPreviewPresentation;
};

export const [getTimelineEmbed, setTimelineEmbed] = createContext<TimelineEmbedApi>();

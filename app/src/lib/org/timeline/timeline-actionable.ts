/**
 * Thin re-exports — visibility / actionable helpers live on TimelineModel.
 */
export {
	actionableAddressesFromTimeline,
	actionableSeededRefsFromTimeline,
	addressVisibleOnTimeline,
	firstActionableAddress,
	recapAddressesFromTimeline,
	soleActionableAddress,
	soleActionableSeededRef,
	timelineSubstepShown,
	type SeededTaskRef,
	type TimelineShowFilter
} from './timeline-model.svelte.js';

package org

import "time"

// DefaultSeedDays is the one default window for the seed CLI, prepare and
// SeedDemo without a plan, so a first boot stages the same activity everywhere.
const DefaultSeedDays = 3

// seedDemoClockDay anchors the default plan when no caller supplies a day, so
// SeedDemo without a plan is deterministic (ids derive from the seed clock).
var seedDemoClockDay = time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)

func defaultSeedPlan(to time.Time) (*FeragameSeedPlanParams, error) {
	return FeragameSeedPlan(DefaultSeedDays, to, DefaultSeedRNG)
}

package org

import (
	"context"
	"time"
)

// One window for the seed CLI, prepare and SeedDemo's zero value, so every
// first boot stages the same activity.
const DefaultSeedDays = 3

// seedDemoClockDay anchors the zero SeedStaging and the committer clock, so
// SeedDemo without a choice is deterministic (ids derive from the seed clock).
var seedDemoClockDay = time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)

// Matrix and plan are exclusive by construction; the zero value is the default
// window ending 2026-11-02, fixed so SeedDemo without a choice stays
// deterministic. Targets that never stage ignore it. Equal values stage equal
// plans: the window is stored resolved to plant days.
type SeedStaging struct {
	matrix bool
	plan   feragameSeedPlanParams
}

// Only the plant-time date of to counts; the RNG is DefaultSeedRNG.
func DefaultSeedStaging(to time.Time) SeedStaging {
	plan, err := feragameSeedPlan(DefaultSeedDays, seedStagingTo(to), DefaultSeedRNG)
	if err != nil {
		// Unreachable: DefaultSeedDays >= 1 and the plant zone ships in time/tzdata.
		panic(err)
	}
	return SeedStaging{plan: *plan}
}

// PlannedSeedStaging rejects days < 1; the matrix is MatrixSeedStaging, never days 0.
func PlannedSeedStaging(days int, to time.Time, rng uint64) (SeedStaging, error) {
	plan, err := feragameSeedPlan(days, seedStagingTo(to), rng)
	if err != nil {
		return SeedStaging{}, err
	}
	return SeedStaging{plan: *plan}, nil
}

func MatrixSeedStaging() SeedStaging { return SeedStaging{matrix: true} }

// seedStagingTo keeps a zero time from planning the year 1.
func seedStagingTo(to time.Time) time.Time {
	if to.IsZero() {
		return seedDemoClockDay
	}
	return to
}

// String is "matrix" or "YYYY-MM-DD..YYYY-MM-DD" in plant time; the seed CLI logs it.
func (s SeedStaging) String() string {
	if s.matrix {
		return "matrix"
	}
	plan := s.window()
	return plan.From.Format(time.DateOnly) + ".." + plan.To.Format(time.DateOnly)
}

func (s SeedStaging) window() feragameSeedPlanParams {
	if s.plan.To.IsZero() {
		return DefaultSeedStaging(seedDemoClockDay).plan
	}
	return s.plan
}

// stage wipes Domain first. With opts.DPPs set, the stream's rows are deleted so
// deterministic seed subject ids can Lock again after --replace; a nil store
// stages through an ephemeral one.
func (s SeedStaging) stage(ctx context.Context, domains OpenDomainStore, configs ConfigStore, opts SeedOptions, scope Scope) error {
	scope, err := scope.Normalize()
	if err != nil {
		return err
	}
	if opts.DPPs != nil {
		if err := opts.DPPs.DeleteByScope(ctx, scope); err != nil {
			return err
		}
	}
	if err := domains.Put(ctx, scope, EmptyDomain()); err != nil {
		return err
	}
	dppStore := opts.DPPs
	if dppStore == nil {
		dppStore = NewMemoryDPPStore()
	}
	c := &TaskCommitter{
		Domains:      domains,
		Configs:      configs,
		Authorizer:   AllowAllAuthorizer{},
		DPPs:         dppStore,
		Files:        opts.Files,
		Signer:       opts.Signer,
		PublicOrigin: opts.PublicOrigin,
		Now:          func() time.Time { return seedDemoClockDay },
	}
	if s.matrix {
		return stageParallelTruckMatrix(ctx, c, scope)
	}
	return stageFeragamePlannedDomain(ctx, c, scope, s.window())
}

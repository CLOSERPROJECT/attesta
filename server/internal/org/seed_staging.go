package org

import (
	"context"
	"time"
)

// DefaultSeedDays is the one default window for the seed CLI, prepare and
// SeedDemo without a choice, so a first boot stages the same activity everywhere.
const DefaultSeedDays = 3

// seedDemoClockDay anchors the zero SeedStaging and the committer clock, so
// SeedDemo without a choice is deterministic (ids derive from the seed clock).
var seedDemoClockDay = time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)

// SeedStaging chooses how SeedDemo stages Domain when its SeedTarget stages it.
// Matrix and plan are exclusive by construction; the zero value is
// DefaultSeedStaging(seedDemoClockDay). Targets that never stage ignore it.
// Equal values stage equal plans: the window is stored resolved to plant days.
type SeedStaging struct {
	matrix bool
	plan   feragameSeedPlanParams
}

// DefaultSeedStaging stages DefaultSeedDays plant days ending on the plant day of to.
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

// stage wipes Domain first. With passports set, org rows are deleted so
// deterministic seed subject ids can Lock again after --replace; a nil store
// stages through an ephemeral one.
func (s SeedStaging) stage(ctx context.Context, domains DomainStore, configs ConfigStore, passports DPPStore, scope Scope) error {
	scope, err := scope.Normalize()
	if err != nil {
		return err
	}
	if passports != nil {
		if err := passports.DeleteByOrg(ctx, scope.Org); err != nil {
			return err
		}
	}
	if err := domains.Put(ctx, scope, EmptyDomain()); err != nil {
		return err
	}
	dppStore := passports
	if dppStore == nil {
		dppStore = NewMemoryDPPStore()
	}
	c := &TaskCommitter{
		Domains:    domains,
		Configs:    configs,
		Authorizer: AllowAllAuthorizer{},
		DPPs:       dppStore,
		Now:        func() time.Time { return seedDemoClockDay },
	}
	if s.matrix {
		return stageParallelTruckMatrix(ctx, c, scope)
	}
	return stageFeragamePlannedDomain(ctx, c, scope, s.window())
}

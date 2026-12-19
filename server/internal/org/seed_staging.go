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
type SeedStaging struct {
	matrix bool
	days   int
	to     time.Time
	rng    uint64
}

// DefaultSeedStaging stages DefaultSeedDays plant days ending on the plant day of to.
func DefaultSeedStaging(to time.Time) SeedStaging {
	return SeedStaging{days: DefaultSeedDays, to: to, rng: DefaultSeedRNG}
}

// PlannedSeedStaging rejects days < 1; the matrix is MatrixSeedStaging, never days 0.
func PlannedSeedStaging(days int, to time.Time, rng uint64) (SeedStaging, error) {
	staging := SeedStaging{days: days, to: to, rng: rng}
	if _, err := staging.plan(); err != nil {
		return SeedStaging{}, err
	}
	return staging, nil
}

func MatrixSeedStaging() SeedStaging { return SeedStaging{matrix: true} }

// String is "matrix" or "YYYY-MM-DD..YYYY-MM-DD" in plant time; the seed CLI logs it.
func (s SeedStaging) String() string {
	if s.matrix {
		return "matrix"
	}
	plan, err := s.plan()
	if err != nil {
		return "invalid"
	}
	loc, err := loadPlantLocation(feragameSeedProfile.Timezone)
	if err != nil {
		return "invalid"
	}
	return plan.From.In(loc).Format(time.DateOnly) + ".." + plan.To.In(loc).Format(time.DateOnly)
}

func (s SeedStaging) plan() (*FeragameSeedPlanParams, error) {
	if s == (SeedStaging{}) {
		s = DefaultSeedStaging(seedDemoClockDay)
	}
	return FeragameSeedPlan(s.days, s.to, s.rng)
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
	plan, err := s.plan()
	if err != nil {
		return err
	}
	return stageFeragamePlannedDomain(ctx, c, scope, *plan)
}

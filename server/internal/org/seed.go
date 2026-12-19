package org

import (
	"context"
	"fmt"
	"time"
)

// SeedTarget selects what SeedDemo writes. Zero value is SeedTargetBoth.
type SeedTarget int

const (
	// SeedTargetBoth puts Active Config then stages Domain per WipeDomain /
	// empty-Domain rules (prior SeedDemo behavior).
	SeedTargetBoth SeedTarget = iota
	// SeedTargetFeragameConfig puts Active Config and (unless KeepDomain) wipes
	// Domain (+ passports) to empty; never stages.
	SeedTargetFeragameConfig
	// SeedTargetFeragameDomain puts Active Config and always wipes+stages Domain.
	SeedTargetFeragameDomain
	// SeedTargetFeragameIdentity is identical to Config;
	// cmd/server pairs it with Feragame Appwrite hard reset.
	SeedTargetFeragameIdentity
	// SeedTargetFeragameFull is identical to Domain (wipe+stage);
	// cmd/server pairs it with Feragame Appwrite hard reset.
	SeedTargetFeragameFull
)

// SeedOptions controls Domain wipe and empty-Domain staging during SeedDemo.
// Only mise run seed / tests should call SeedDemo; WipeDomain follows Seed Replace —
// never ungated in prod.
//
// Staging runs when WipeDomain is set, or when Domain is missing or empty
// (no JobInstances and no Submissions). SkipEmptyDomainStaging opts out of that
// missing/empty path so callers can keep Active Config without staged data.
// Target narrows the write surface; see SeedTarget.
type SeedOptions struct {
	WipeDomain bool
	// SkipEmptyDomainStaging keeps a missing or empty Domain untouched when
	// WipeDomain is false. API/smoke helpers that only want Active Config
	// set this — without it, EmptyDomain() would pick up the focused fixture.
	SkipEmptyDomainStaging bool
	// DPPs is wiped for the org when Domain is rebuilt (seed --replace /
	// Feragame targets). Optional in tests that never lock; mise run seed must wire it.
	DPPs DPPStore
	// KeepDomain is valid only with Feragame Config/Identity: put Active Config
	// and leave Domain (+ passports) untouched. Rejected for Domain/Full.
	KeepDomain bool
	// Target selects Feragame config/domain/identity/full or both (default).
	Target SeedTarget
	// Plan stages Domain via stageFeragamePlannedDomain. Nil constructs a
	// default short plan (1 plant weekday ending 2026-11-02, DefaultSeedRNG)
	// unless Matrix is set.
	Plan *FeragameSeedPlanParams
	// Matrix stages the parallel-truck fixture (CLI --days 0) instead of a plan.
	Matrix bool
}

// SeedDemo applies the demo Feragame fixture per opts.Target:
//   - SeedTargetBoth (default): Active Config, then Domain when WipeDomain is set
//     or Domain is missing/empty (unless SkipEmptyDomainStaging).
//   - SeedTargetFeragameConfig / Identity: Active Config; wipe Domain to empty
//     unless KeepDomain; never stages.
//   - SeedTargetFeragameDomain / Full: Active Config + always wipe + stage
//     (KeepDomain is invalid).
//
// Every SeedDemo path first drops retired stream keys under the fixture org
// (Active Config, versioned configs, Domain) so renamed-fixture orphans do not
// survive a normal seed. KeepDomain still leaves the fixture stream's Domain
// (+ passports) untouched.
//
// Demo/fixture only — product hosts must not require this demo seed path.
// There is no harness /api/runs snapshot PUT — reset is this re-seed path.
func SeedDemo(ctx context.Context, domains DomainStore, configs ConfigStore, opts SeedOptions) (OrgConfig, error) {
	if configs == nil {
		return OrgConfig{}, fmt.Errorf("org: config store required")
	}
	if err := pruneRetiredFixtureStreams(ctx, domains, configs); err != nil {
		return OrgConfig{}, err
	}
	switch opts.Target {
	case SeedTargetFeragameConfig, SeedTargetFeragameIdentity:
		if opts.KeepDomain {
			return SeedFixtureConfigStore(configs)
		}
		return seedDemoFeragameEmptyDomain(ctx, domains, configs, opts.DPPs)
	case SeedTargetFeragameDomain, SeedTargetFeragameFull:
		if opts.KeepDomain {
			return OrgConfig{}, fmt.Errorf("org: KeepDomain is only valid with Feragame config/identity targets")
		}
		return seedDemoBoth(ctx, domains, configs, SeedOptions{
			WipeDomain: true,
			DPPs:       opts.DPPs,
			Plan:       opts.Plan,
			Matrix:     opts.Matrix,
		})
	default:
		if opts.KeepDomain {
			return OrgConfig{}, fmt.Errorf("org: KeepDomain is only valid with Feragame config/identity targets")
		}
		return seedDemoBoth(ctx, domains, configs, opts)
	}
}

// pruneRetiredFixtureStreams removes Active Config, configs, and Domain for every
// stream under the Feragame fixture org except the fixture stream key.
func pruneRetiredFixtureStreams(ctx context.Context, domains DomainStore, configs ConfigStore) error {
	scope := FeragameScope()
	if err := configs.DeleteExceptStream(ctx, scope.Org, scope.Stream); err != nil {
		return fmt.Errorf("org seed: prune retired configs: %w", err)
	}
	if domains == nil {
		return nil
	}
	if err := domains.DeleteExceptStream(ctx, scope.Org, scope.Stream); err != nil {
		return fmt.Errorf("org seed: prune retired domains: %w", err)
	}
	return nil
}

func seedDemoBoth(ctx context.Context, domains DomainStore, configs ConfigStore, opts SeedOptions) (OrgConfig, error) {
	cfg, err := SeedFixtureConfigStore(configs)
	if err != nil {
		return OrgConfig{}, err
	}
	scope, err := ScopeFromConfig(cfg)
	if err != nil {
		return OrgConfig{}, err
	}
	if !opts.WipeDomain {
		if domains == nil {
			return cfg, nil
		}
		empty, err := domainSeedEmpty(ctx, domains, scope)
		if err != nil {
			return OrgConfig{}, err
		}
		if !empty || opts.SkipEmptyDomainStaging {
			return cfg, nil
		}
	}
	if domains == nil {
		return OrgConfig{}, fmt.Errorf("org: domain store required to seed Domain")
	}
	if err := seedStagedDemoDomain(ctx, domains, configs, opts.DPPs, scope, opts.Plan, opts.Matrix); err != nil {
		return OrgConfig{}, err
	}
	return cfg, nil
}

func seedDemoFeragameEmptyDomain(ctx context.Context, domains DomainStore, configs ConfigStore, passports DPPStore) (OrgConfig, error) {
	cfg, err := SeedFixtureConfigStore(configs)
	if err != nil {
		return OrgConfig{}, err
	}
	scope, err := ScopeFromConfig(cfg)
	if err != nil {
		return OrgConfig{}, err
	}
	if domains == nil {
		return OrgConfig{}, fmt.Errorf("org: domain store required for Feragame empty-Domain seed")
	}
	if passports != nil {
		if err := passports.DeleteByOrg(ctx, scope.Org); err != nil {
			return OrgConfig{}, err
		}
	}
	if err := domains.Put(ctx, scope, EmptyDomain()); err != nil {
		return OrgConfig{}, err
	}
	return cfg, nil
}

// domainSeedEmpty is true when nothing is stored for scope, or only a bare Put
// of no JobInstances and no Submissions (entities alone do not count as staged
// demo data). The Open Domain cannot decide this: a stream whose instances are
// all closed reads as empty, and seeding it would overwrite them. A stream with
// closed instances has been Committed to, so its revision is past the Put's.
func domainSeedEmpty(ctx context.Context, domains DomainStore, scope Scope) (bool, error) {
	revision, err := domains.Revision(ctx, scope)
	if err != nil || revision == 0 {
		return err == nil, err
	}
	if revision > 1 {
		return false, nil
	}
	open, err := domains.GetOpen(ctx, scope)
	if err != nil {
		return false, err
	}
	return len(open.JobInstances) == 0 && len(open.Submissions) == 0, nil
}

// seedDemoClockDay is the plant day the default (nil Plan) short seed ends on.
var seedDemoClockDay = time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)

// seedStagedDemoDomain wipes then stages Domain. Matrix uses the parallel-truck
// fixture; otherwise stageFeragamePlannedDomain. A nil plan (and Matrix false)
// becomes one plant weekday ending seedDemoClockDay with DefaultSeedRNG.
//
// When passports is set, org rows are deleted before Domain Put so deterministic
// seed subject ids can Lock again after --replace / --feragame-domain / --feragame-full.
// A nil passports store still stages Domain facts via an ephemeral DPPStore for lock.
func seedStagedDemoDomain(ctx context.Context, domains DomainStore, configs ConfigStore, passports DPPStore, scope Scope, plan *FeragameSeedPlanParams, matrix bool) error {
	if matrix {
		return StageParallelTruckMatrix(ctx, domains, configs, passports)
	}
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
	if plan == nil {
		plan, err = FeragameSeedPlan(1, seedDemoClockDay, DefaultSeedRNG)
		if err != nil {
			return err
		}
	}
	c := &TaskCommitter{
		Domains:    domains,
		Configs:    configs,
		Authorizer: AllowAllAuthorizer{},
		DPPs:       dppStore,
		Now:        func() time.Time { return seedDemoClockDay },
	}
	return stageFeragamePlannedDomain(ctx, c, scope, *plan)
}

func seedCommit(ctx context.Context, c *TaskCommitter, scope Scope, op OperatorIdentity, req CommitRequest) (CommitResult, error) {
	res, err := c.Commit(ctx, scope, op, req)
	if err != nil {
		return CommitResult{}, fmt.Errorf("org seed %s: %w", req.TaskPath, err)
	}
	return res, nil
}

func seedLotRegisterValue(client, numeroFir string, palletCount, truckWeightAfter float64) map[string]any {
	return map[string]any{
		"client":           client,
		"wasteCode":        "160214",
		"numeroFir":        numeroFir,
		"palletCount":      palletCount,
		"truckWeightAfter": truckWeightAfter,
		"notes":            "",
	}
}

// FixtureConfigRoles returns the Feragame Config role catalog (demo all-roles membership).
func FixtureConfigRoles() ([]string, error) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		return nil, err
	}
	return append([]string(nil), cfg.Roles...), nil
}

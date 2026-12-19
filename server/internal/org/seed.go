package org

import (
	"context"
	"fmt"
	"time"
)

// SeedScope selects what SeedDemo writes. Zero value is SeedScopeBoth.
type SeedScope int

const (
	// SeedScopeBoth puts Active Config then stages Domain per WipeDomain /
	// empty-Domain rules (prior SeedDemo behavior).
	SeedScopeBoth SeedScope = iota
	// SeedScopeFeragameConfig puts Active Config and (unless KeepDomain) wipes
	// Domain (+ passports) to empty; never stages.
	SeedScopeFeragameConfig
	// SeedScopeFeragameDomain puts Active Config and always wipes+stages Domain.
	SeedScopeFeragameDomain
	// SeedScopeFeragameIdentity is identical to Config;
	// cmd/server pairs it with Feragame Appwrite hard reset.
	SeedScopeFeragameIdentity
	// SeedScopeFeragameFull is identical to Domain (wipe+stage);
	// cmd/server pairs it with Feragame Appwrite hard reset.
	SeedScopeFeragameFull
)

// SeedOptions controls Domain wipe and empty-Domain staging during SeedDemo.
// Only mise run seed / tests should call SeedDemo; WipeDomain follows Seed Replace —
// never ungated in prod.
//
// Staging runs when WipeDomain is set, or when Domain is missing or empty
// (no JobInstances and no Submissions). SkipEmptyDomainStaging opts out of that
// missing/empty path so callers can keep Active Config without staged data.
// Scope narrows the write surface; see SeedScope.
type SeedOptions struct {
	WipeDomain bool
	// SkipEmptyDomainStaging keeps a missing or empty Domain untouched when
	// WipeDomain is false. API/smoke helpers that only want Active Config
	// set this — without it, EmptyDomain() would pick up the focused fixture.
	SkipEmptyDomainStaging bool
	// DPPs is wiped for the org when Domain is rebuilt (seed --replace /
	// Feragame scopes). Optional in tests that never lock; mise run seed must wire it.
	DPPs DPPStore
	// KeepDomain is valid only with Feragame Config/Identity: put Active Config
	// and leave Domain (+ passports) untouched. Rejected for Domain/Full.
	KeepDomain bool
	// Scope selects Feragame config/domain/identity/full or both (default).
	Scope SeedScope
	// Plan stages Domain via stageFeragamePlannedDomain. Nil constructs a
	// default short plan (1 plant weekday ending 2026-11-02, DefaultSeedRNG)
	// unless Matrix is set.
	Plan *FeragameSeedPlanParams
	// Matrix stages the parallel-truck fixture (CLI --days 0) instead of a plan.
	Matrix bool
	// ConfigSet is every Config to seed; nil seeds EmbeddedConfigSet.
	ConfigSet *ConfigSet
}

// SeedDemo applies the demo Feragame fixture per opts.Scope:
//   - SeedScopeBoth (default): Active Config, then Domain when WipeDomain is set
//     or Domain is missing/empty (unless SkipEmptyDomainStaging).
//   - SeedScopeFeragameConfig / Identity: Active Config; wipe Domain to empty
//     unless KeepDomain; never stages.
//   - SeedScopeFeragameDomain / Full: Active Config + always wipe + stage
//     (KeepDomain is invalid).
//
// Every SeedDemo path first seeds the whole Config set (SeedConfigSet): it drops
// streams of the set's orgs that the set no longer has, so renamed-fixture
// orphans do not survive a normal seed. KeepDomain still leaves the fixture
// stream's Domain (+ passports) untouched.
//
// Demo/fixture only — product hosts must not require this demo seed path.
// There is no harness /api/runs snapshot PUT — reset is this re-seed path.
func SeedDemo(ctx context.Context, domains DomainStore, configs ConfigStore, opts SeedOptions) (OrgConfig, error) {
	if configs == nil {
		return OrgConfig{}, fmt.Errorf("org: config store required")
	}
	set := opts.ConfigSet
	if set == nil {
		embedded, err := EmbeddedConfigSet()
		if err != nil {
			return OrgConfig{}, err
		}
		set = &embedded
	}
	// Feragame scopes manage only the Feragame stream's Domain: other streams of
	// the set get their Active Config refreshed but are never wiped by them.
	replace := opts.WipeDomain && (opts.Scope == SeedScopeBoth)
	if err := SeedConfigSet(ctx, domains, configs, opts.DPPs, *set, ConfigSetSeedOptions{Replace: replace}); err != nil {
		return OrgConfig{}, err
	}
	cfg, err := seedFeragameScope(ctx, domains, configs, opts)
	if err != nil {
		return OrgConfig{}, err
	}
	// After the Feragame stage: a demo may take inputs from the Passports staging issues.
	if err := ReplayChainDemosWith(ctx, domains, configs, opts.DPPs, *set, ReplayOptions{SkipMissingUpstream: true}); err != nil {
		return OrgConfig{}, err
	}
	return cfg, nil
}

func seedFeragameScope(ctx context.Context, domains DomainStore, configs ConfigStore, opts SeedOptions) (OrgConfig, error) {
	switch opts.Scope {
	case SeedScopeFeragameConfig, SeedScopeFeragameIdentity:
		if opts.KeepDomain {
			return SeedFixtureConfigStore(configs)
		}
		return seedDemoFeragameEmptyDomain(ctx, domains, configs, opts.DPPs)
	case SeedScopeFeragameDomain, SeedScopeFeragameFull:
		if opts.KeepDomain {
			return OrgConfig{}, fmt.Errorf("org: KeepDomain is only valid with Feragame config/identity scopes")
		}
		return seedDemoBoth(ctx, domains, configs, SeedOptions{
			WipeDomain: true,
			DPPs:       opts.DPPs,
			Plan:       opts.Plan,
			Matrix:     opts.Matrix,
		})
	default:
		if opts.KeepDomain {
			return OrgConfig{}, fmt.Errorf("org: KeepDomain is only valid with Feragame config/identity scopes")
		}
		return seedDemoBoth(ctx, domains, configs, opts)
	}
}

type ConfigSetSeedOptions struct {
	// Replace rewrites every stream's Domain to empty and drops its Passports.
	// Without it only a missing Domain is written.
	Replace bool
}

// SeedConfigSet puts every Config of the set as its stream's Active Config, then
// drops the streams of the set's orgs that the set no longer has. Orgs outside
// the set are never touched. Domain and Passport wipes are per stream scope.
func SeedConfigSet(ctx context.Context, domains DomainStore, configs ConfigStore, passports DPPStore, set ConfigSet, opts ConfigSetSeedOptions) error {
	if configs == nil {
		return fmt.Errorf("org: config store required")
	}
	if err := ValidateChainSet(set); err != nil {
		return err
	}
	inSet := map[Scope]bool{}
	orgs := map[string]bool{}
	for _, cfg := range set.Configs {
		scope, err := ScopeFromConfig(cfg)
		if err != nil {
			return fmt.Errorf("org seed: %w", err)
		}
		inSet[scope] = true
		orgs[scope.Org] = true
		if err := configs.Put(ctx, scope, cfg.Version, cfg); err != nil {
			return err
		}
		if err := configs.SetActiveVersion(ctx, scope, cfg.Version); err != nil {
			return err
		}
		if domains == nil {
			continue
		}
		wipe := opts.Replace
		if !wipe {
			// A bare Put already counts as empty and rewriting it would push the
			// revision past what domainSeedEmpty reads as "never committed to".
			revision, err := domains.Revision(ctx, scope)
			if err != nil {
				return err
			}
			wipe = revision == 0
		}
		if !wipe {
			continue
		}
		if passports != nil {
			if err := passports.DeleteByScope(ctx, scope); err != nil {
				return err
			}
		}
		if err := domains.Put(ctx, scope, EmptyDomain()); err != nil {
			return err
		}
	}
	for slug := range orgs {
		streams, err := configs.ListStreams(ctx, slug)
		if err != nil {
			return fmt.Errorf("org seed: list streams of %s: %w", slug, err)
		}
		for _, stream := range streams {
			scope := Scope{Org: slug, Stream: stream}
			if inSet[scope] {
				continue
			}
			if err := configs.DeleteStream(ctx, scope); err != nil {
				return fmt.Errorf("org seed: prune config %s/%s: %w", slug, stream, err)
			}
			if domains != nil {
				if err := domains.DeleteStream(ctx, scope); err != nil {
					return fmt.Errorf("org seed: prune domain %s/%s: %w", slug, stream, err)
				}
			}
			if passports != nil {
				if err := passports.DeleteByScope(ctx, scope); err != nil {
					return fmt.Errorf("org seed: prune passports %s/%s: %w", slug, stream, err)
				}
			}
		}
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
		if err := passports.DeleteByScope(ctx, scope); err != nil {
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
		if err := passports.DeleteByScope(ctx, scope); err != nil {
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

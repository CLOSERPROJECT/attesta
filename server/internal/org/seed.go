package org

import (
	"context"
	"fmt"
)

type SeedTarget int

const (
	// SeedTargetBoth puts Active Config then stages Domain per WipeDomain /
	// empty-Domain rules.
	SeedTargetBoth SeedTarget = iota
	// SeedTargetFeragameConfig never stages; unless KeepDomain it wipes Domain
	// (+ passports) to empty.
	SeedTargetFeragameConfig
	// SeedTargetFeragameDomain always wipes and stages Domain.
	SeedTargetFeragameDomain
	// SeedTargetFeragameIdentity acts as Config; cmd/server pairs it with the
	// Feragame Appwrite hard reset.
	SeedTargetFeragameIdentity
	// SeedTargetFeragameFull acts as Domain; cmd/server pairs it with the
	// Feragame Appwrite hard reset.
	SeedTargetFeragameFull
)

// SeedOptions controls Domain wipe and staging during SeedDemo. WipeDomain
// follows Seed Replace, so never ungated in prod.
//
// Staging runs when WipeDomain is set, or when Domain is missing or empty
// (no JobInstances and no Submissions).
type SeedOptions struct {
	WipeDomain bool
	// SkipEmptyDomainStaging keeps a missing or empty Domain untouched when
	// WipeDomain is false. API/smoke helpers that only want Active Config
	// set this — without it, EmptyDomain() would pick up the focused fixture.
	SkipEmptyDomainStaging bool
	// DPPs is wiped for the org when Domain is rebuilt; mise run seed must wire
	// it so deterministic seed subject ids can Lock again.
	DPPs DPPStore
	// KeepDomain is valid only with Feragame Config/Identity: put Active Config
	// and leave Domain (+ passports) untouched. Rejected for Domain/Full.
	KeepDomain bool
	Target     SeedTarget
	// Staging is ignored by targets that never stage.
	Staging SeedStaging
}

// SeedDemo applies the demo Feragame fixture per opts.Target.
//
// Every path first drops retired stream keys under the fixture org (Active
// Config, versioned configs, Domain) so renamed-fixture orphans do not survive
// a normal seed; KeepDomain still leaves the fixture stream's Domain untouched.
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
			Staging:    opts.Staging,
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
	if err := opts.Staging.stage(ctx, domains, configs, opts.DPPs, scope); err != nil {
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

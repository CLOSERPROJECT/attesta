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

// WipeDomain follows Seed Replace, so never ungated in prod.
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
	// Files takes the uploads of the chain demos; with DPPs set, the replay needs it.
	Files FileStore
	// Signer and PublicOrigin must be those of the server that will show the Passports: it
	// cannot check what another key or address signed. A nil Signer leaves them unsigned.
	Signer       Signer
	PublicOrigin string
	// KeepDomain is valid only with Feragame Config/Identity: put Active Config
	// and leave Domain (+ passports) untouched. Rejected for Domain/Full.
	KeepDomain bool
	Target     SeedTarget
	// Staging is ignored by targets that never stage.
	Staging SeedStaging
	// ConfigSet is every Config to seed; nil seeds EmbeddedConfigSet.
	ConfigSet *ConfigSet
}

// Every path first seeds the whole Config set (SeedConfigSet): it drops streams
// of the set's orgs that the set no longer has, so renamed-fixture orphans do
// not survive a normal seed; KeepDomain still leaves the fixture stream's Domain
// untouched.
//
// Demo/fixture only — product hosts must not require this demo seed path.
// There is no harness /api/runs snapshot PUT — reset is this re-seed path.
func SeedDemo(ctx context.Context, domains OpenDomainStore, configs ConfigStore, opts SeedOptions) (OrgConfig, error) {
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
	// Feragame targets manage only the Feragame stream's Domain: other streams of
	// the set get their Active Config refreshed but are never wiped by them.
	replace := opts.WipeDomain && opts.Target == SeedTargetBoth
	if err := SeedConfigSet(ctx, domains, configs, opts.DPPs, *set, ConfigSetSeedOptions{Replace: replace}); err != nil {
		return OrgConfig{}, err
	}
	cfg, err := seedFeragameTarget(ctx, domains, configs, opts)
	if err != nil {
		return OrgConfig{}, err
	}
	// After the Feragame stage: a demo may take inputs from the Passports staging issues.
	if err := ReplayChainDemosWith(ctx, domains, configs, opts.DPPs, opts.Files, *set, ReplayOptions{
		SkipMissingUpstream: true,
		Signer:              opts.Signer,
		PublicOrigin:        opts.PublicOrigin,
	}); err != nil {
		return OrgConfig{}, err
	}
	return cfg, nil
}

func seedFeragameTarget(ctx context.Context, domains OpenDomainStore, configs ConfigStore, opts SeedOptions) (OrgConfig, error) {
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
		opts.WipeDomain = true
		return seedDemoBoth(ctx, domains, configs, opts)
	default:
		if opts.KeepDomain {
			return OrgConfig{}, fmt.Errorf("org: KeepDomain is only valid with Feragame config/identity targets")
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
func SeedConfigSet(ctx context.Context, domains OpenDomainStore, configs ConfigStore, passports DPPStore, set ConfigSet, opts ConfigSetSeedOptions) error {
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

func seedDemoBoth(ctx context.Context, domains OpenDomainStore, configs ConfigStore, opts SeedOptions) (OrgConfig, error) {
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
	if err := opts.Staging.stage(ctx, domains, configs, opts, scope); err != nil {
		return OrgConfig{}, err
	}
	return cfg, nil
}

func seedDemoFeragameEmptyDomain(ctx context.Context, domains OpenDomainStore, configs ConfigStore, passports DPPStore) (OrgConfig, error) {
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
func domainSeedEmpty(ctx context.Context, domains OpenDomainStore, scope Scope) (bool, error) {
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

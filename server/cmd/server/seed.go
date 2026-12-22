package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

// Empty-only presence marker: when this org exists and Replace is false, Seed skips
// identity/taxonomy/catalog rewrite but still applies org SeedDemo when OrgConfigs is set.
const demoFixtureMarkerOrgSlug = "organization-1"

// Narrow IdentityStore surface for Seed; full IdentityStore remains the HTTP/session type.
type seedIdentity interface {
	GetOrganizationBySlug(ctx context.Context, slug string) (*IdentityOrg, error)
	DeleteOrganizationAsAdmin(ctx context.Context, orgSlug string) error
	UpdateOrganizationAsAdmin(ctx context.Context, currentSlug, name, logoFileID string, roles []IdentityRole) (IdentityOrg, error)
	CreateOrganizationAsAdmin(ctx context.Context, name string) (IdentityOrg, error)
	UpdateEmailVerification(ctx context.Context, userID string, verified bool) error
	UpdateUserLabels(ctx context.Context, userID string, labels []string) (IdentityUser, error)
	EnsureUserAccount(ctx context.Context, email, password, name string) (IdentityUser, error)
	GetUserByEmail(ctx context.Context, email string) (IdentityUser, error)
	ListOrganizationMemberships(ctx context.Context, orgSlug string) ([]IdentityMembership, error)
	AddOrganizationUserByIDAsAdmin(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (IdentityMembership, error)
}

var _ seedIdentity = (*appwriteIdentity)(nil)

type SeedDeps struct {
	Identity seedIdentity
	Store    Store
	// Workflow YAMLs and categories.yaml; empty defaults to "config".
	ConfigDir string
	// Empty uses ConfigDir/categories.yaml.
	CategoriesPath string
	// Rewrite even when the marker org exists (local only).
	Replace bool
	// Optional org stores. When set, SeedDemo runs after identity+catalog;
	// Replace wipes Domain (+ DPPs when OrgDPPs is set). Only the
	// seed command / mise run seed wires these — product boot (ensureOrgStores)
	// must not call SeedDemo.
	OrgDomains org.OpenDomainStore
	OrgConfigs org.ConfigStore
	OrgDPPs    org.DPPStore
	OrgFiles   org.FileStore
	// StreamRecords gets the names in ConfigDir/streams.yaml, when it is empty or with
	// Replace. Nil leaves Streams unnamed. Feragame targets never touch it.
	StreamRecords streams.Records
	// Feragame targets skip Formata and bypass the empty-only marker; Domain wipe
	// is default unless KeepDomain (config/identity only). Identity/full also
	// hard-reset Feragame Appwrite (not orgs 1–3).
	OrgTarget org.SeedTarget
	// KeepDomain leaves Domain untouched with Feragame config/identity targets.
	KeepDomain bool
	// Staging is ignored by targets that never stage Domain.
	Staging org.SeedStaging
	// ConfigSet is every Org Config to seed and the orgs to create identity for;
	// nil uses the embedded set.
	ConfigSet *org.ConfigSet
	// Nil picks a time-based source in Seed.
	RNG     catalogStreamRNG
	Fixture *demoFixture
	Now     func() time.Time
}

func (d SeedDeps) configSet() (org.ConfigSet, error) {
	if d.ConfigSet != nil {
		return *d.ConfigSet, nil
	}
	return org.EmbeddedConfigSet()
}

func seedTargetFeragame(target org.SeedTarget) bool {
	switch target {
	case org.SeedTargetFeragameConfig, org.SeedTargetFeragameDomain,
		org.SeedTargetFeragameIdentity, org.SeedTargetFeragameFull:
		return true
	default:
		return false
	}
}

func seedTargetFeragameNeedsIdentity(target org.SeedTarget) bool {
	return target == org.SeedTargetFeragameIdentity || target == org.SeedTargetFeragameFull
}

// Empty-only (default): if the marker org already exists, skip identity/taxonomy/catalog
// rewrite and still apply org SeedDemo (prune retired streams + fixture Active Config).
// Pass Replace to rewrite identity/taxonomy/catalog and wipe Domain.
//
// Apply order is intentional: identity → taxonomy → catalog streams → instances → org →
// names of the calculated Streams.
// Feragame targets skip Formata; identity/full hard-reset Feragame Appwrite only.
//
// Seed does not create the Appwrite project or API key (use prepare for that) and
// does not read ATTESTA_SEED (hosts gate via PrepareDemoStack / ADR-0004).
func Seed(ctx context.Context, deps SeedDeps) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if seedTargetFeragame(deps.OrgTarget) {
		return seedFeragame(ctx, deps)
	}

	if deps.Identity == nil {
		return fmt.Errorf("seed: identity is required")
	}
	if deps.Store == nil {
		return fmt.Errorf("seed: store is required")
	}

	if !deps.Replace {
		_, err := deps.Identity.GetOrganizationBySlug(ctx, demoFixtureMarkerOrgSlug)
		switch {
		case err == nil:
			// Empty-only: skip identity/taxonomy/catalog rewrite, but still apply
			// org SeedDemo so retired stream keys are pruned and Active Config
			// stays aligned with the fixture. Orgs new to the set still get an
			// identity, or a re-seed would leave their Configs without members.
			set, err := deps.configSet()
			if err != nil {
				return err
			}
			if setOrgs, setUsers := demoFixtureOrgsFromSet(set); len(setOrgs) > 0 {
				if err := seedDemoIdentity(ctx, deps.Identity, demoFixture{Orgs: setOrgs, Users: setUsers}, false); err != nil {
					return err
				}
			}
			return seedOrgsAndStreams(ctx, deps)
		case errors.Is(err, ErrIdentityNotFound):
		default:
			return fmt.Errorf("seed: marker org lookup: %w", err)
		}
	}

	fixture := defaultDemoFixture()
	if deps.Fixture != nil {
		fixture = *deps.Fixture
	} else {
		set, err := deps.configSet()
		if err != nil {
			return err
		}
		fixture = demoFixtureWithConfigSet(fixture, set)
	}
	fixture = demoFixtureWithPlatformAdminFromEnv(fixture)

	if err := seedDemoIdentity(ctx, deps.Identity, fixture, deps.Replace); err != nil {
		return err
	}

	configDir := strings.TrimSpace(deps.ConfigDir)
	if configDir == "" {
		configDir = "config"
	}
	categoriesPath := resolveCategoriesSeedPath(deps.CategoriesPath, configDir)
	if err := seedTaxonomyFromFile(ctx, deps.Store, categoriesPath); err != nil {
		return fmt.Errorf("seed: taxonomy: %w", err)
	}

	rng := deps.RNG
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	now := time.Now().UTC()
	if deps.Now != nil {
		now = deps.Now().UTC()
	}
	catalogResult, err := seedCatalogStreams(ctx, deps.Store, configDir, now, rng)
	if err != nil {
		return fmt.Errorf("seed: catalog streams: %w", err)
	}
	if _, err := seedDemoInstances(ctx, deps.Store, catalogResult.Catalog, now); err != nil {
		return fmt.Errorf("seed: instances: %w", err)
	}

	return seedOrgsAndStreams(ctx, deps)
}

func seedFeragame(ctx context.Context, deps SeedDeps) error {
	if deps.OrgConfigs == nil {
		return fmt.Errorf("seed: org config store required for Feragame targets")
	}
	if !deps.KeepDomain && deps.OrgDomains == nil {
		return fmt.Errorf("seed: org domain store required for Feragame targets")
	}
	if seedTargetFeragameNeedsIdentity(deps.OrgTarget) {
		if deps.Identity == nil {
			return fmt.Errorf("seed: identity is required for --feragame-identity/--feragame-full")
		}
		fixture := feragameDemoFixture()
		if deps.Fixture != nil {
			fixture = *deps.Fixture
		}
		fixture = demoFixtureWithPlatformAdminFromEnv(fixture)
		if err := seedDemoIdentity(ctx, deps.Identity, fixture, true); err != nil {
			return err
		}
	}
	return applyOrgSeed(ctx, deps)
}

// seedOrgsAndStreams runs in this order because Streams are calculated from Org Configs.
func seedOrgsAndStreams(ctx context.Context, deps SeedDeps) error {
	if err := applyOrgSeed(ctx, deps); err != nil {
		return err
	}
	if err := seedStreams(ctx, deps); err != nil {
		return fmt.Errorf("seed: streams: %w", err)
	}
	return nil
}

func applyOrgSeed(ctx context.Context, deps SeedDeps) error {
	if deps.OrgConfigs == nil {
		return nil
	}
	opts := org.SeedOptions{
		WipeDomain: deps.Replace,
		DPPs:       deps.OrgDPPs,
		Files:      deps.OrgFiles,
		Target:     deps.OrgTarget,
		KeepDomain: deps.KeepDomain,
		Staging:    deps.Staging,
		ConfigSet:  deps.ConfigSet,
	}
	if _, err := org.SeedDemo(ctx, deps.OrgDomains, deps.OrgConfigs, opts); err != nil {
		return fmt.Errorf("seed: org: %w", err)
	}
	return nil
}

func seedDemoIdentity(ctx context.Context, identity seedIdentity, fixture demoFixture, replace bool) error {
	if replace {
		for _, org := range fixture.Orgs {
			slug := demoOrgSlug(org.Name)
			if err := identity.DeleteOrganizationAsAdmin(ctx, slug); err != nil && !errors.Is(err, ErrIdentityNotFound) {
				return fmt.Errorf("seed identity: delete org %s: %w", slug, err)
			}
		}
	}

	orgBySlug := make(map[string]IdentityOrg, len(fixture.Orgs))
	for _, orgDef := range fixture.Orgs {
		slug := demoOrgSlug(orgDef.Name)
		existing, err := identity.GetOrganizationBySlug(ctx, slug)
		switch {
		case err == nil:
			updated, updErr := identity.UpdateOrganizationAsAdmin(ctx, existing.Slug, orgDef.Name, existing.LogoFileID, append([]IdentityRole(nil), orgDef.Roles...))
			if updErr != nil {
				return fmt.Errorf("seed identity: update org %s: %w", slug, updErr)
			}
			orgBySlug[updated.Slug] = updated
		case errors.Is(err, ErrIdentityNotFound):
			created, createErr := identity.CreateOrganizationAsAdmin(ctx, orgDef.Name)
			if createErr != nil {
				return fmt.Errorf("seed identity: create org %s: %w", orgDef.Name, createErr)
			}
			updated, updErr := identity.UpdateOrganizationAsAdmin(ctx, created.Slug, orgDef.Name, created.LogoFileID, append([]IdentityRole(nil), orgDef.Roles...))
			if updErr != nil {
				return fmt.Errorf("seed identity: set roles %s: %w", created.Slug, updErr)
			}
			orgBySlug[updated.Slug] = updated
		default:
			return fmt.Errorf("seed identity: lookup org %s: %w", slug, err)
		}
	}

	for _, userDef := range fixture.Users {
		user, err := ensureDemoFixtureUser(ctx, identity, userDef)
		if err != nil {
			return err
		}
		if err := identity.UpdateEmailVerification(ctx, user.ID, true); err != nil {
			return fmt.Errorf("seed identity: verify %s: %w", userDef.Email, err)
		}
		user.EmailVerified = true

		labels := make([]string, 0, 8)
		adminOrgs := make(map[string]struct{}, len(userDef.OrgAdminSlugs))
		for _, orgSlug := range userDef.OrgAdminSlugs {
			orgSlug = strings.TrimSpace(orgSlug)
			if orgSlug == "" {
				continue
			}
			adminOrgs[orgSlug] = struct{}{}
		}
		if len(adminOrgs) > 0 {
			labels = append(labels, identityOrgAdminLabel)
		}
		// MembershipRoles alone must still create org membership; OrgAdminSlugs
		// only gates isOrgAdmin + the org-admin identity label.
		membershipOrgs := make(map[string]struct{}, len(adminOrgs)+len(userDef.MembershipRoles))
		for orgSlug := range adminOrgs {
			membershipOrgs[orgSlug] = struct{}{}
		}
		for orgSlug := range userDef.MembershipRoles {
			orgSlug = strings.TrimSpace(orgSlug)
			if orgSlug == "" {
				continue
			}
			membershipOrgs[orgSlug] = struct{}{}
		}
		for orgSlug := range membershipOrgs {
			if _, ok := orgBySlug[orgSlug]; !ok {
				return fmt.Errorf("seed identity: unknown org slug %q for %s", orgSlug, userDef.Email)
			}
			_, isOrgAdmin := adminOrgs[orgSlug]
			roleSlugs := append([]string(nil), userDef.MembershipRoles[orgSlug]...)
			if err := ensureDemoOrgMembership(ctx, identity, orgSlug, user, roleSlugs, isOrgAdmin); err != nil {
				return err
			}
			for _, roleSlug := range roleSlugs {
				if encoded := encodeIdentityRoleLabel(roleSlug); encoded != "" {
					labels = append(labels, encoded)
				}
			}
		}
		if len(labels) > 0 {
			if _, err := identity.UpdateUserLabels(ctx, user.ID, uniqueIdentityStrings(labels)); err != nil {
				return fmt.Errorf("seed identity: labels %s: %w", userDef.Email, err)
			}
		}
	}
	return nil
}

func ensureDemoFixtureUser(ctx context.Context, identity seedIdentity, userDef demoFixtureUser) (IdentityUser, error) {
	email := strings.ToLower(strings.TrimSpace(userDef.Email))
	password := strings.TrimSpace(userDef.Password)
	if email == "" || password == "" {
		return IdentityUser{}, fmt.Errorf("seed identity: user email and password are required")
	}
	user, err := identity.EnsureUserAccount(ctx, email, password, userDef.Name)
	if err != nil {
		return IdentityUser{}, fmt.Errorf("seed identity: ensure user %s: %w", email, err)
	}
	if strings.TrimSpace(user.ID) == "" {
		loaded, loadErr := identity.GetUserByEmail(ctx, email)
		if loadErr != nil {
			return IdentityUser{}, fmt.Errorf("seed identity: load user %s: %w", email, loadErr)
		}
		return loaded, nil
	}
	return user, nil
}

func ensureDemoOrgMembership(ctx context.Context, identity seedIdentity, orgSlug string, user IdentityUser, roleSlugs []string, isOrgAdmin bool) error {
	memberships, err := identity.ListOrganizationMemberships(ctx, orgSlug)
	if err != nil {
		return fmt.Errorf("seed identity: list memberships %s: %w", orgSlug, err)
	}
	for _, m := range memberships {
		if strings.TrimSpace(m.UserID) == strings.TrimSpace(user.ID) || strings.EqualFold(m.Email, user.Email) {
			return nil
		}
	}
	if _, err := identity.AddOrganizationUserByIDAsAdmin(ctx, orgSlug, user.ID, roleSlugs, isOrgAdmin); err != nil {
		return fmt.Errorf("seed identity: add %s to %s: %w", user.Email, orgSlug, err)
	}
	return nil
}

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/slug"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestSeedEmptyOnlyNoopsWhenMarkerOrgExists(t *testing.T) {
	store := taxonomy.NewMemoryStore()
	idp := newSeedFakeIdentity()
	idp.orgs[demoFixtureMarkerOrgSlug] = identity.Org{
		ID: demoFixtureMarkerOrgSlug, Slug: demoFixtureMarkerOrgSlug, Name: "Organization 1",
	}

	err := seedFixtures(t.Context(), SeedDeps{
		Identity: idp,
		Store:    store,
	})
	if err != nil {
		t.Fatalf("Seed: %v", err)
	}
	cats, err := store.ListCategories(t.Context())
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	if len(cats) != 0 {
		t.Fatalf("taxonomy changed on empty-only no-op: %d categories", len(cats))
	}
}

func TestSeedAppliesIdentityWhenEmpty(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@attesta.com")
	t.Setenv("ADMIN_PASSWORD", "admin@attesta.com")

	store := taxonomy.NewMemoryStore()
	identity := newSeedFakeIdentity()
	dir := writeSeedTestConfigDir(t)

	err := seedFixtures(t.Context(), SeedDeps{
		Identity:  identity,
		Store:     store,
		ConfigDir: dir,
	})
	if err != nil {
		t.Fatalf("Seed: %v", err)
	}

	org, err := identity.GetOrganizationBySlug(t.Context(), demoFixtureMarkerOrgSlug)
	if err != nil {
		t.Fatalf("marker org missing after seed: %v", err)
	}
	if org.ID != demoFixtureMarkerOrgSlug {
		t.Fatalf("org ID = %q, want shared fixture id %q", org.ID, demoFixtureMarkerOrgSlug)
	}
	if len(org.Roles) == 0 {
		t.Fatal("expected org roles on fixture organization")
	}

	for _, email := range []string{
		"admin@attesta.com", "admin@org1.com", "admin@org2.com", "admin@org3.com",
		demoOrgAdminUserEmail, demoAdministrationUserEmail, demoLogisticUserEmail, demoLineUserEmail,
	} {
		user, err := identity.GetUserByEmail(t.Context(), email)
		if err != nil {
			t.Fatalf("user %s: %v", email, err)
		}
		if !user.EmailVerified {
			t.Fatalf("user %s must be email-verified (ADR 0003)", email)
		}
	}

	memberships, err := identity.ListOrganizationMemberships(t.Context(), demoFixtureMarkerOrgSlug)
	if err != nil {
		t.Fatalf("memberships: %v", err)
	}
	if len(memberships) < 2 {
		t.Fatalf("memberships = %d, want platform admin + org admin", len(memberships))
	}

	feragameOrg, err := identity.GetOrganizationBySlug(t.Context(), demoFeragameOrgSlug)
	if err != nil {
		t.Fatalf("org: %v", err)
	}
	if feragameOrg.Slug != demoFeragameOrgSlug {
		t.Fatalf("org slug = %q", feragameOrg.Slug)
	}
	feragameMemberships, err := identity.ListOrganizationMemberships(t.Context(), demoFeragameOrgSlug)
	if err != nil {
		t.Fatalf("org memberships: %v", err)
	}
	// platform admin + org all-roles + administration / logistic / line
	if len(feragameMemberships) < 5 {
		t.Fatalf("org memberships = %d, want platform admin + 4 org operators", len(feragameMemberships))
	}

	wantOrgAdmin := map[string]bool{
		"admin@attesta.com":         true,
		demoOrgAdminUserEmail:       true,
		demoAdministrationUserEmail: false,
		demoLogisticUserEmail:       false,
		demoLineUserEmail:           false,
	}
	for email, wantAdmin := range wantOrgAdmin {
		user, err := identity.GetUserByEmail(t.Context(), email)
		if err != nil {
			t.Fatalf("user %s: %v", email, err)
		}
		if user.IsOrgAdmin != wantAdmin {
			t.Fatalf("%s IsOrgAdmin = %v, want %v (roles=%v)", email, user.IsOrgAdmin, wantAdmin, user.RoleSlugs)
		}
	}
	for _, m := range feragameMemberships {
		wantAdmin, ok := wantOrgAdmin[strings.ToLower(strings.TrimSpace(m.Email))]
		if !ok {
			continue
		}
		if m.IsOrgAdmin != wantAdmin {
			t.Fatalf("membership %s IsOrgAdmin = %v, want %v roles=%v", m.Email, m.IsOrgAdmin, wantAdmin, m.RoleSlugs)
		}
	}
}

func TestSeedDemoIdentityMemberWithoutOrgAdmin(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	idp := newSeedFakeIdentity()
	fixture := demoFixture{
		Orgs: []demoFixtureOrg{{
			Name:  "Feragame",
			Roles: []identity.Role{{Slug: "logistic", Name: "Logistic"}},
		}},
		Users: []demoFixtureUser{{
			Email:    demoLogisticUserEmail,
			Password: demoLogisticUserEmail,
			Name:     "Living Logistic",
			MembershipRoles: map[string][]string{
				demoFeragameOrgSlug: {"logistic"},
			},
		}},
	}
	if err := seedDemoIdentity(ctx, idp, fixture, false); err != nil {
		t.Fatalf("seedDemoIdentity: %v", err)
	}
	user, err := idp.GetUserByEmail(ctx, demoLogisticUserEmail)
	if err != nil {
		t.Fatalf("GetUserByEmail: %v", err)
	}
	if user.IsOrgAdmin {
		t.Fatalf("operator must not be org-admin, roles=%v", user.RoleSlugs)
	}
	memberships, err := idp.ListOrganizationMemberships(ctx, demoFeragameOrgSlug)
	if err != nil {
		t.Fatalf("ListOrganizationMemberships: %v", err)
	}
	if len(memberships) != 1 {
		t.Fatalf("memberships = %d, want 1", len(memberships))
	}
	if memberships[0].IsOrgAdmin {
		t.Fatal("membership must not be org-admin")
	}
	if len(memberships[0].RoleSlugs) != 1 || memberships[0].RoleSlugs[0] != "logistic" {
		t.Fatalf("RoleSlugs = %v, want [logistic]", memberships[0].RoleSlugs)
	}
}

func TestSeedOrgStoresWipeDomainOnReplace(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@attesta.com")
	t.Setenv("ADMIN_PASSWORD", "admin@attesta.com")

	domains := org.NewMemoryDomainStore()
	configs := org.NewMemoryConfigStore()
	passports := org.NewMemoryDPPStore()
	seeded := org.EmptyDomain()
	seeded.Entities["lot"] = org.EntityMap{"L1": {"client": "NO"}}
	if err := domains.Put(t.Context(), org.FeragameScope(), seeded); err != nil {
		t.Fatal(err)
	}
	if err := passports.Create(t.Context(), org.DPPRecord{
		Org: "feragame", Stream: "pv-recovery", SubjectID: org.SeedLoadCOID, GTIN: "1", Lot: "a", Serial: "s",
		Snapshot: map[string]any{}, IssuedAt: "t", DigitalLink: "/1/a/s",
	}); err != nil {
		t.Fatal(err)
	}

	dir := writeSeedTestConfigDir(t)
	if err := seedFixtures(t.Context(), SeedDeps{
		Identity:   newSeedFakeIdentity(),
		Store:      taxonomy.NewMemoryStore(),
		ConfigDir:  dir,
		Replace:    true,
		OrgDomains: domains,
		OrgConfigs: configs,
		OrgDPPs:    passports, OrgFiles: org.NewMemoryFileStore(),
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	got, err := domains.GetOpen(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Kind("lot")["L1"]; ok {
		t.Fatal("pre-replace L1 must not survive staged rebuild")
	}
	if len(got.Kind("truck")) == 0 || len(got.Kind("lot")) == 0 {
		t.Fatalf("staged Domain missing trucks/lots: trucks=%#v lots=%#v", got.Kind("truck"), got.Kind("lot"))
	}
	if len(got.Submissions) == 0 || len(got.JobInstances) == 0 {
		t.Fatalf("staged Domain empty after replace: submissions=%d instances=%d", len(got.Submissions), len(got.JobInstances))
	}
	if _, err := passports.Get(t.Context(), org.FeragameScope(), org.SeedLoadCOID); !errors.Is(err, org.ErrNotFound) {
		t.Fatalf("pre-replace passport must be cleared: %v", err)
	}
	locked, _, err := domains.ListEntitiesByKind(t.Context(), org.FeragameScope(), "lot")
	if err != nil {
		t.Fatal(err)
	}
	for id, facts := range locked {
		if facts["locked"] != true {
			continue
		}
		if _, err := passports.Get(t.Context(), org.FeragameScope(), id); err != nil {
			t.Fatalf("locked lot %s passport after replace = %v", id, err)
		}
	}
	version, err := configs.ActiveVersion(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if version != fixtureVersion(t) {
		t.Fatalf("active = %q", version)
	}
}

func TestSeedEmptyStoreSeedsOrgsOneToThree(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@attesta.com")
	t.Setenv("ADMIN_PASSWORD", "admin@attesta.com")

	store := taxonomy.NewMemoryStore()
	idp := newSeedFakeIdentity()
	if err := seedFixtures(t.Context(), SeedDeps{
		Identity:  idp,
		Store:     store,
		ConfigDir: writeSeedTestConfigDir(t),
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	cats, err := store.ListCategories(t.Context())
	if err != nil || len(cats) == 0 {
		t.Fatalf("categories=%v err=%v", cats, err)
	}
	for n, wantRoles := range map[string][]string{
		"1": {"chemist", "mechanic", "supervisor"},
		"2": {"analyst"},
		"3": {"qainspector"},
	} {
		slug, email := "organization-"+n, "admin@org"+n+".com"
		org, err := idp.GetOrganizationBySlug(t.Context(), slug)
		if err != nil {
			t.Fatalf("%s: %v", slug, err)
		}
		for _, role := range wantRoles {
			if !slices.ContainsFunc(org.Roles, func(r identity.Role) bool { return r.Slug == role }) {
				t.Errorf("%s roles = %v, missing %s", slug, org.Roles, role)
			}
		}
		memberships, err := idp.ListOrganizationMemberships(t.Context(), slug)
		if err != nil {
			t.Fatalf("%s memberships: %v", slug, err)
		}
		i := slices.IndexFunc(memberships, func(m identity.Membership) bool { return m.Email == email })
		if i < 0 {
			t.Fatalf("%s is not a member of %s", email, slug)
		}
		for _, role := range wantRoles {
			if !slices.Contains(memberships[i].RoleSlugs, role) {
				t.Errorf("%s roles = %v, missing %s", email, memberships[i].RoleSlugs, role)
			}
		}
	}
}

func TestSeedErrorsOnMissingTaxonomyFile(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@attesta.com")
	t.Setenv("ADMIN_PASSWORD", "admin@attesta.com")

	dir := writeSeedTestConfigDir(t)
	err := seedFixtures(t.Context(), SeedDeps{
		Identity:       newSeedFakeIdentity(),
		Store:          taxonomy.NewMemoryStore(),
		ConfigDir:      dir,
		CategoriesPath: filepath.Join(t.TempDir(), "missing.yaml"),
	})
	if err == nil {
		t.Fatal("expected missing taxonomy file error")
	}
	if !strings.Contains(err.Error(), "taxonomy") {
		t.Fatalf("err = %v, want taxonomy wrap", err)
	}
}

func TestSeedReplaceFromArgs(t *testing.T) {
	if !seedReplaceFromArgs([]string{"--replace"}) {
		t.Fatal("expected --replace")
	}
	if seedReplaceFromArgs(nil) {
		t.Fatal("expected no replace")
	}
}

func TestSeedTargetFromArgs(t *testing.T) {
	target, err := seedTargetFromArgs(nil)
	if err != nil || target != org.SeedTargetBoth {
		t.Fatalf("default = %v %v, want Both", target, err)
	}
	cases := []struct {
		flag string
		want org.SeedTarget
	}{
		{"--feragame-config", org.SeedTargetFeragameConfig},
		{"--feragame-domain", org.SeedTargetFeragameDomain},
		{"--feragame-identity", org.SeedTargetFeragameIdentity},
		{"--feragame-full", org.SeedTargetFeragameFull},
	}
	for _, tc := range cases {
		target, err = seedTargetFromArgs([]string{tc.flag})
		if err != nil || target != tc.want {
			t.Fatalf("%s = %v %v, want %v", tc.flag, target, err, tc.want)
		}
	}
	if _, err := seedTargetFromArgs([]string{"--feragame-config", "--feragame-full"}); err == nil {
		t.Fatal("expected mutual exclusion error")
	}
}

func TestSeedKeepDomainFromArgs(t *testing.T) {
	keep, err := seedKeepDomainFromArgs(nil, org.SeedTargetFeragameConfig)
	if err != nil || keep {
		t.Fatalf("default = %v %v", keep, err)
	}
	keep, err = seedKeepDomainFromArgs([]string{"--feragame-config", "--keep-domain"}, org.SeedTargetFeragameConfig)
	if err != nil || !keep {
		t.Fatalf("config keep = %v %v", keep, err)
	}
	keep, err = seedKeepDomainFromArgs([]string{"--feragame-identity", "--keep-domain"}, org.SeedTargetFeragameIdentity)
	if err != nil || !keep {
		t.Fatalf("identity keep = %v %v", keep, err)
	}
	if _, err := seedKeepDomainFromArgs([]string{"--feragame-domain", "--keep-domain"}, org.SeedTargetFeragameDomain); err == nil {
		t.Fatal("expected keep-domain rejected with domain")
	}
	if _, err := seedKeepDomainFromArgs([]string{"--keep-domain"}, org.SeedTargetBoth); err == nil {
		t.Fatal("expected keep-domain rejected with default target")
	}
}

func TestSeedUsageDocumentsPlanFlags(t *testing.T) {
	for _, want := range []string{"--days N", "--to YYYY-MM-DD", "--rng N", "default 3", "--days 0", "matrix"} {
		if !strings.Contains(seedUsage, want) {
			t.Errorf("seedUsage missing %q", want)
		}
	}
}

func TestSeedUsageExamplesUseAttestaBinary(t *testing.T) {
	if !strings.Contains(seedUsage, "./attesta seed --feragame-full") {
		t.Fatal("seedUsage examples must show ./attesta seed (not on PATH in deploy)")
	}
	if strings.Contains(seedUsage, "\n  attesta seed") {
		t.Fatal("seedUsage examples must not assume attesta is on PATH")
	}
	if strings.Contains(seedUsage, "mise run seed -- --") {
		t.Fatal("seedUsage examples must not use mise -- passthrough as primary form")
	}
}

func TestSeedStagingFromArgs(t *testing.T) {
	// 23:30 UTC on 2026-12-14 is already the 15th in Rome.
	now := time.Date(2026, 12, 14, 23, 30, 0, 0, time.UTC)
	planned := func(days int, to time.Time, rng uint64) org.SeedStaging {
		t.Helper()
		staging, err := org.PlannedSeedStaging(days, to, rng)
		if err != nil {
			t.Fatal(err)
		}
		return staging
	}
	nov22 := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)

	t.Run("empty-only default is a short window ending on the plant day of now", func(t *testing.T) {
		got, err := seedStagingFromArgs(nil, org.SeedTargetBoth, false, now)
		if err != nil || got != org.DefaultSeedStaging(now) {
			t.Fatalf("staging = %v, %v", got, err)
		}
		if got.String() != "2026-12-13..2026-12-15" {
			t.Fatalf("span = %s", got)
		}
	})

	cases := []struct {
		name    string
		args    []string
		target  org.SeedTarget
		replace bool
		want    org.SeedStaging
		span    string
	}{
		{"space form", []string{"--feragame-domain", "--days", "7", "--rng", "9", "--to", "2026-11-22"}, org.SeedTargetFeragameDomain, false, planned(7, nov22, 9), "2026-11-16..2026-11-22"},
		{"equals form", []string{"--feragame-full", "--days=7", "--rng=9", "--to=2026-11-22"}, org.SeedTargetFeragameFull, false, planned(7, nov22, 9), "2026-11-16..2026-11-22"},
		{"replace accepts flags", []string{"--replace", "--days", "3"}, org.SeedTargetBoth, true, org.DefaultSeedStaging(now), "2026-12-13..2026-12-15"},
		{"domain without flags is the short default", []string{"--feragame-domain"}, org.SeedTargetFeragameDomain, false, org.DefaultSeedStaging(now), "2026-12-13..2026-12-15"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := seedStagingFromArgs(tc.args, tc.target, tc.replace, now)
			if err != nil || got != tc.want {
				t.Fatalf("staging = %v, %v; want %v", got, err, tc.want)
			}
			if got.String() != tc.span {
				t.Fatalf("span = %s, want %s", got, tc.span)
			}
		})
	}

	t.Run("days 0 is the matrix", func(t *testing.T) {
		for _, args := range [][]string{
			{"--feragame-domain", "--days", "0"},
			{"--feragame-domain", "--days=0", "--to", "2026-11-22", "--rng", "4"},
		} {
			got, err := seedStagingFromArgs(args, org.SeedTargetFeragameDomain, false, now)
			if err != nil || got != org.MatrixSeedStaging() || got.String() != "matrix" {
				t.Fatalf("%v: staging=%v err=%v; want matrix", args, got, err)
			}
		}
	})

	t.Run("flags need a staging target", func(t *testing.T) {
		for _, tc := range []struct {
			args   []string
			target org.SeedTarget
		}{
			{[]string{"--feragame-config", "--days", "7"}, org.SeedTargetFeragameConfig},
			{[]string{"--feragame-identity", "--rng", "1"}, org.SeedTargetFeragameIdentity},
			{[]string{"--to", "2026-11-22"}, org.SeedTargetBoth},
		} {
			if _, err := seedStagingFromArgs(tc.args, tc.target, false, now); err == nil {
				t.Fatalf("%v: expected error", tc.args)
			}
		}
	})

	t.Run("bad values", func(t *testing.T) {
		for _, args := range [][]string{
			{"--feragame-domain", "--days", "-1"},
			{"--feragame-domain", "--days", "many"},
			{"--feragame-domain", "--days"},
			{"--feragame-domain", "--to", "22/11/2026"},
			{"--feragame-domain", "--to"},
			{"--feragame-domain", "--rng", "-3"},
			{"--feragame-domain", "--rng=x"},
			{"--feragame-domain", "--rng"},
		} {
			if _, err := seedStagingFromArgs(args, org.SeedTargetFeragameDomain, false, now); err == nil {
				t.Fatalf("%v: expected error", args)
			}
		}
	})
}

func TestSeedFeragameConfigKeepDomainLeavesDomain(t *testing.T) {
	domains := org.NewMemoryDomainStore()
	configs := org.NewMemoryConfigStore()
	passports := org.NewMemoryDPPStore()
	marker := org.EmptyDomain()
	marker.Entities = map[string]org.EntityMap{"lot": {"L1": {"client": "NO"}}}
	marker.Submissions = []org.Submission{{JobID: "intake", TaskID: "register"}}
	if err := domains.Put(t.Context(), org.FeragameScope(), marker); err != nil {
		t.Fatal(err)
	}
	if err := passports.Create(t.Context(), org.DPPRecord{
		Org: "feragame", Stream: "pv-recovery", SubjectID: org.SeedLoadCOID, GTIN: "1", Lot: "a", Serial: "s",
		Snapshot: map[string]any{}, IssuedAt: "t", DigitalLink: "/1/a/s",
	}); err != nil {
		t.Fatal(err)
	}

	if err := seedFixtures(t.Context(), SeedDeps{
		OrgConfigs: configs,
		OrgDomains: domains,
		OrgDPPs:    passports, OrgFiles: org.NewMemoryFileStore(),
		OrgTarget:  org.SeedTargetFeragameConfig,
		KeepDomain: true,
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	version, err := configs.ActiveVersion(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if version != fixtureVersion(t) {
		t.Fatalf("active = %q", version)
	}
	got, err := domains.GetOpen(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind("lot")["L1"] == nil || len(got.Submissions) != 1 {
		t.Fatalf("Domain must be kept: %#v", got)
	}
	if _, err := passports.Get(t.Context(), org.FeragameScope(), org.SeedLoadCOID); err != nil {
		t.Fatalf("passport must be kept: %v", err)
	}
}

func TestSeedFeragameConfigWipesDomainSkipsIdentityAndTaxonomy(t *testing.T) {
	store := taxonomy.NewMemoryStore()
	idp := newSeedFakeIdentity()
	idp.orgs[demoFixtureMarkerOrgSlug] = identity.Org{
		ID: demoFixtureMarkerOrgSlug, Slug: demoFixtureMarkerOrgSlug, Name: "Organization 1",
	}
	domains := org.NewMemoryDomainStore()
	configs := org.NewMemoryConfigStore()
	passports := org.NewMemoryDPPStore()
	marker := org.EmptyDomain()
	marker.Entities = map[string]org.EntityMap{"lot": {"L1": {"client": "NO"}}}
	marker.Submissions = []org.Submission{{JobID: "intake", TaskID: "register"}}
	if err := domains.Put(t.Context(), org.FeragameScope(), marker); err != nil {
		t.Fatal(err)
	}

	idp.deleteOrgFn = func(_ context.Context, orgSlug string) error {
		t.Fatalf("feragame-config must not touch Appwrite (delete %s)", orgSlug)
		return nil
	}

	if err := seedFixtures(t.Context(), SeedDeps{
		Identity:   idp,
		Store:      store,
		OrgDomains: domains,
		OrgConfigs: configs,
		OrgDPPs:    passports, OrgFiles: org.NewMemoryFileStore(),
		OrgTarget: org.SeedTargetFeragameConfig,
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	if _, err := idp.GetOrganizationBySlug(t.Context(), demoFeragameOrgSlug); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("feragame Appwrite org must not be created: %v", err)
	}
	cats, err := store.ListCategories(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 0 {
		t.Fatalf("taxonomy must be skipped: %d categories", len(cats))
	}
	got, err := domains.GetOpen(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.JobInstances) != 0 || len(got.Submissions) != 0 || got.Kind("lot")["L1"] != nil {
		t.Fatalf("feragame-config Domain not empty: %#v", got)
	}
	if _, ok := got.Kind("truck")[org.SeedTruckID]; ok {
		t.Fatal("feragame-config must not stage Domain")
	}
}

func TestSeedFeragameDomainWipesAndStagesWithoutIdentity(t *testing.T) {
	store := taxonomy.NewMemoryStore()
	idp := newSeedFakeIdentity()
	domains := org.NewMemoryDomainStore()
	configs := org.NewMemoryConfigStore()
	passports := org.NewMemoryDPPStore()
	marker := org.EmptyDomain()
	marker.Entities = map[string]org.EntityMap{"lot": {"L1": {"client": "NO"}}}
	marker.Submissions = []org.Submission{{JobID: "intake", TaskID: "register"}}
	if err := domains.Put(t.Context(), org.FeragameScope(), marker); err != nil {
		t.Fatal(err)
	}

	idp.deleteOrgFn = func(_ context.Context, orgSlug string) error {
		t.Fatalf("feragame-domain must not touch Appwrite (delete %s)", orgSlug)
		return nil
	}

	if err := seedFixtures(t.Context(), SeedDeps{
		Identity:   idp,
		Store:      store,
		OrgDomains: domains,
		OrgConfigs: configs,
		OrgDPPs:    passports, OrgFiles: org.NewMemoryFileStore(),
		OrgTarget: org.SeedTargetFeragameDomain,
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	if _, err := idp.GetOrganizationBySlug(t.Context(), demoFeragameOrgSlug); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("feragame Appwrite org must not be created: %v", err)
	}
	got, err := domains.GetOpen(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Kind("lot")["L1"]; ok {
		t.Fatal("pre-wipe L1 must not survive")
	}
	if len(got.Kind("truck")) == 0 || len(got.Kind("lot")) == 0 {
		t.Fatalf("staged Domain missing trucks/lots: trucks=%#v lots=%#v", got.Kind("truck"), got.Kind("lot"))
	}
}

func TestSeedFeragameDomainStagesThePlan(t *testing.T) {
	staging, err := org.PlannedSeedStaging(7, time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC), org.DefaultSeedRNG)
	if err != nil {
		t.Fatal(err)
	}
	domains := org.NewMemoryDomainStore()
	if err := seedFixtures(t.Context(), SeedDeps{
		OrgDomains: domains,
		OrgConfigs: org.NewMemoryConfigStore(),
		OrgDPPs:    org.NewMemoryDPPStore(), OrgFiles: org.NewMemoryFileStore(),
		OrgTarget: org.SeedTargetFeragameDomain,
		Staging:   staging,
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	got, err := domains.GetOpen(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if n := len(got.Kind("truck")); n == 0 {
		t.Fatal("planned week staged no trucks")
	}
	openLots := 0
	for _, facts := range got.Kind("lot") {
		if facts["status"] == "open" {
			openLots++
		}
	}
	if openLots != 1 {
		t.Fatalf("open lots = %d, want 1", openLots)
	}
}

func TestSeedFeragameDomainDays0StagesMatrix(t *testing.T) {
	domains := org.NewMemoryDomainStore()
	if err := seedFixtures(t.Context(), SeedDeps{
		OrgDomains: domains,
		OrgConfigs: org.NewMemoryConfigStore(),
		OrgDPPs:    org.NewMemoryDPPStore(), OrgFiles: org.NewMemoryFileStore(),
		OrgTarget: org.SeedTargetFeragameDomain,
		Staging:   org.MatrixSeedStaging(),
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	got, err := domains.GetOpen(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	trucks := got.Kind("truck")
	if _, ok := trucks[org.SeedTruckID]; !ok {
		t.Fatalf("matrix truck A missing %s: %#v", org.SeedTruckID, trucks)
	}
	if _, ok := trucks[org.SeedTruckBID]; !ok {
		t.Fatalf("matrix truck B missing %s: %#v", org.SeedTruckBID, trucks)
	}
	lots := got.Kind("lot")
	if _, ok := lots[org.SeedLoadCOID]; !ok {
		t.Fatalf("matrix lot CO missing: %#v", lots)
	}
	if _, ok := lots[org.SeedLoadDAID]; !ok {
		t.Fatalf("matrix lot DA missing: %#v", lots)
	}
	if _, ok := lots[org.SeedTruckBLotID]; !ok {
		t.Fatalf("matrix lot B missing: %#v", lots)
	}
}

func TestSeedFeragameIdentityHardResetsIdentityWipesDomainSkipsTaxonomy(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@attesta.com")
	t.Setenv("ADMIN_PASSWORD", "admin@attesta.com")

	store := taxonomy.NewMemoryStore()
	idp := newSeedFakeIdentity()
	// Marker org present — full-stack empty-only would no-op; Feragame identity must still run.
	idp.orgs[demoFixtureMarkerOrgSlug] = identity.Org{
		ID: demoFixtureMarkerOrgSlug, Slug: demoFixtureMarkerOrgSlug, Name: "Organization 1",
	}
	domains := org.NewMemoryDomainStore()
	configs := org.NewMemoryConfigStore()
	passports := org.NewMemoryDPPStore()
	marker := org.EmptyDomain()
	marker.Entities = map[string]org.EntityMap{"lot": {"L1": {"client": "NO"}}}
	marker.Submissions = []org.Submission{{JobID: "intake", TaskID: "register"}}
	if err := domains.Put(t.Context(), org.FeragameScope(), marker); err != nil {
		t.Fatal(err)
	}
	if err := passports.Create(t.Context(), org.DPPRecord{
		Org: "feragame", Stream: "pv-recovery", SubjectID: org.SeedLoadCOID, GTIN: "1", Lot: "a", Serial: "s",
		Snapshot: map[string]any{}, IssuedAt: "t", DigitalLink: "/1/a/s",
	}); err != nil {
		t.Fatal(err)
	}

	deleted := false
	idp.deleteOrgFn = func(_ context.Context, orgSlug string) error {
		if orgSlug == demoFeragameOrgSlug {
			deleted = true
		}
		if orgSlug == demoFixtureMarkerOrgSlug {
			t.Fatal("feragame-identity must not delete organization-1")
		}
		delete(idp.orgs, orgSlug)
		delete(idp.memberships, orgSlug)
		return nil
	}

	if err := seedFixtures(t.Context(), SeedDeps{
		Identity:   idp,
		Store:      store,
		OrgDomains: domains,
		OrgConfigs: configs,
		OrgDPPs:    passports, OrgFiles: org.NewMemoryFileStore(),
		OrgTarget: org.SeedTargetFeragameIdentity,
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	if !deleted {
		t.Fatal("expected Feragame org hard delete")
	}
	if _, err := idp.GetOrganizationBySlug(t.Context(), demoFeragameOrgSlug); err != nil {
		t.Fatalf("feragame org missing: %v", err)
	}
	if _, err := idp.GetOrganizationBySlug(t.Context(), "organization-2"); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("orgs 1–3 must not be created: %v", err)
	}
	cats, err := store.ListCategories(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 0 {
		t.Fatalf("taxonomy must be skipped: %d categories", len(cats))
	}
	version, err := configs.ActiveVersion(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if version != fixtureVersion(t) {
		t.Fatalf("active = %q", version)
	}
	got, err := domains.GetOpen(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.JobInstances) != 0 || len(got.Submissions) != 0 || got.Kind("lot")["L1"] != nil {
		t.Fatalf("feragame-identity Domain not empty: %#v", got)
	}
	if _, ok := got.Kind("truck")[org.SeedTruckID]; ok {
		t.Fatal("feragame-identity must not stage Domain")
	}
	if _, err := passports.Get(t.Context(), org.FeragameScope(), org.SeedLoadCOID); !errors.Is(err, org.ErrNotFound) {
		t.Fatalf("passport after feragame-identity = %v, want ErrNotFound", err)
	}
	for _, email := range []string{
		demoOrgAdminUserEmail, demoAdministrationUserEmail, demoLogisticUserEmail, demoLineUserEmail,
	} {
		if _, err := idp.GetUserByEmail(t.Context(), email); err != nil {
			t.Fatalf("org user %s: %v", email, err)
		}
	}
}

func TestSeedFeragameFullHardResetsAndStages(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@attesta.com")
	t.Setenv("ADMIN_PASSWORD", "admin@attesta.com")

	store := taxonomy.NewMemoryStore()
	idp := newSeedFakeIdentity()
	idp.orgs[demoFixtureMarkerOrgSlug] = identity.Org{
		ID: demoFixtureMarkerOrgSlug, Slug: demoFixtureMarkerOrgSlug, Name: "Organization 1",
	}
	domains := org.NewMemoryDomainStore()
	configs := org.NewMemoryConfigStore()
	passports := org.NewMemoryDPPStore()
	marker := org.EmptyDomain()
	marker.Entities = map[string]org.EntityMap{"lot": {"L1": {"client": "NO"}}}
	marker.Submissions = []org.Submission{{JobID: "intake", TaskID: "register"}}
	if err := domains.Put(t.Context(), org.FeragameScope(), marker); err != nil {
		t.Fatal(err)
	}

	deleted := false
	idp.deleteOrgFn = func(_ context.Context, orgSlug string) error {
		if orgSlug == demoFeragameOrgSlug {
			deleted = true
		}
		if orgSlug == demoFixtureMarkerOrgSlug {
			t.Fatal("feragame-full must not delete organization-1")
		}
		delete(idp.orgs, orgSlug)
		delete(idp.memberships, orgSlug)
		return nil
	}

	if err := seedFixtures(t.Context(), SeedDeps{
		Identity:   idp,
		Store:      store,
		OrgDomains: domains,
		OrgConfigs: configs,
		OrgDPPs:    passports, OrgFiles: org.NewMemoryFileStore(),
		OrgTarget: org.SeedTargetFeragameFull,
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	if !deleted {
		t.Fatal("expected Feragame org hard delete")
	}
	if _, err := idp.GetOrganizationBySlug(t.Context(), demoFeragameOrgSlug); err != nil {
		t.Fatalf("feragame org missing: %v", err)
	}
	if _, err := idp.GetOrganizationBySlug(t.Context(), "organization-2"); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("orgs 1–3 must not be created: %v", err)
	}
	cats, err := store.ListCategories(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 0 {
		t.Fatalf("taxonomy must be skipped: %d categories", len(cats))
	}
	got, err := domains.GetOpen(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Kind("lot")["L1"]; ok {
		t.Fatal("pre-wipe L1 must not survive")
	}
	if len(got.Kind("truck")) == 0 || len(got.Kind("lot")) == 0 {
		t.Fatalf("staged Domain missing trucks/lots: trucks=%#v lots=%#v", got.Kind("truck"), got.Kind("lot"))
	}
	locked, _, err := domains.ListEntitiesByKind(t.Context(), org.FeragameScope(), "lot")
	if err != nil {
		t.Fatal(err)
	}
	for id, facts := range locked {
		if facts["locked"] != true {
			continue
		}
		if _, err := passports.Get(t.Context(), org.FeragameScope(), id); err != nil {
			t.Fatalf("locked lot %s passport after feragame-full = %v", id, err)
		}
	}
	version, err := configs.ActiveVersion(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if version != fixtureVersion(t) {
		t.Fatalf("active = %q", version)
	}
}

func TestSeedFeragameIdentityRequiresIdentityAndLivingStores(t *testing.T) {
	err := seedFixtures(t.Context(), SeedDeps{
		OrgDomains: org.NewMemoryDomainStore(),
		OrgConfigs: org.NewMemoryConfigStore(),
		OrgTarget:  org.SeedTargetFeragameIdentity,
	})
	if err == nil || !strings.Contains(err.Error(), "identity is required") {
		t.Fatalf("err = %v, want identity required", err)
	}
	err = seedFixtures(t.Context(), SeedDeps{
		Identity:   newSeedFakeIdentity(),
		OrgDomains: org.NewMemoryDomainStore(),
		OrgTarget:  org.SeedTargetFeragameIdentity,
	})
	if err == nil || !strings.Contains(err.Error(), "org config store required") {
		t.Fatalf("err = %v, want org config required", err)
	}
	err = seedFixtures(t.Context(), SeedDeps{
		Identity:   newSeedFakeIdentity(),
		OrgConfigs: org.NewMemoryConfigStore(),
		OrgTarget:  org.SeedTargetFeragameIdentity,
	})
	if err == nil || !strings.Contains(err.Error(), "org domain store required") {
		t.Fatalf("err = %v, want org domain required", err)
	}
}

func TestSeedIdentityStoreRequiresEnv(t *testing.T) {
	t.Setenv("APPWRITE_ENDPOINT", "")
	t.Setenv("APPWRITE_PROJECT_ID", "")
	t.Setenv("APPWRITE_API_KEY", "")
	if _, err := seedIdentityStore(nil); err == nil {
		t.Fatal("expected missing env error")
	}
}

func TestSeedIdentityStoreRequiresAllOfGivenCredentials(t *testing.T) {
	t.Parallel()
	if _, err := seedIdentityStore(&identity.Config{}); err == nil {
		t.Fatal("expected missing credentials error")
	}
	store, err := seedIdentityStore(&identity.Config{Endpoint: "http://appwrite/v1", ProjectID: "attesta", APIKey: "key"})
	if err != nil {
		t.Fatalf("seedIdentityStore: %v", err)
	}
	if store == nil {
		t.Fatal("expected identity")
	}
}

func TestSeedRequiresIdentityAndStore(t *testing.T) {
	t.Parallel()
	if err := seedFixtures(t.Context(), SeedDeps{Store: taxonomy.NewMemoryStore()}); err == nil || !strings.Contains(err.Error(), "identity is required") {
		t.Fatalf("err = %v, want identity required", err)
	}
	if err := seedFixtures(t.Context(), SeedDeps{Identity: newSeedFakeIdentity()}); err == nil || !strings.Contains(err.Error(), "store is required") {
		t.Fatalf("err = %v, want store required", err)
	}
}

func TestSeedCanceledContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := seedFixtures(ctx, SeedDeps{Identity: newSeedFakeIdentity(), Store: taxonomy.NewMemoryStore()})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestSeedMarkerLookupGenericError(t *testing.T) {
	t.Parallel()
	want := errors.New("appwrite timeout")
	identity := &identitytest.Store{
		GetOrganizationBySlugFunc: func(context.Context, string) (*identity.Org, error) {
			return nil, want
		},
	}
	err := seedFixtures(t.Context(), SeedDeps{Identity: identity, Store: taxonomy.NewMemoryStore()})
	if err == nil || !strings.Contains(err.Error(), "marker org lookup") {
		t.Fatalf("err = %v, want marker org lookup wrap", err)
	}
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want wrap of %v", err, want)
	}
}

func TestSeedEmptyConfigDirUsesExplicitCategoriesPath(t *testing.T) {
	dir := writeSeedTestConfigDir(t)
	err := seedFixtures(t.Context(), SeedDeps{
		Identity:       newSeedFakeIdentity(),
		Store:          taxonomy.NewMemoryStore(),
		ConfigDir:      "",
		CategoriesPath: filepath.Join(dir, "categories.yaml"),
		Fixture:        &demoFixture{},
	})
	if err != nil {
		t.Fatalf("Seed: %v", err)
	}
}

func TestSeedCustomFixtureSucceeds(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "")
	t.Setenv("ADMIN_PASSWORD", "")

	store := taxonomy.NewMemoryStore()
	dir := writeSeedTestConfigDir(t)
	fixture := demoFixture{
		Orgs: []demoFixtureOrg{{
			Name:  "Organization 1",
			Roles: []identity.Role{{Slug: "chemist", Name: "Chemist", Palette: "blue"}},
		}},
		Users: []demoFixtureUser{{
			Email:         "admin@org1.com",
			Password:      "admin@org1.com",
			Name:          "Org Admin",
			OrgAdminSlugs: []string{"organization-1"},
			MembershipRoles: map[string][]string{
				"organization-1": {"chemist"},
			},
		}},
	}
	if err := seedFixtures(t.Context(), SeedDeps{
		Identity:  newSeedFakeIdentity(),
		Store:     store,
		ConfigDir: dir,
		Fixture:   &fixture,
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	cats, err := store.ListCategories(t.Context())
	if err != nil || len(cats) == 0 {
		t.Fatalf("categories=%v err=%v", cats, err)
	}
}

func TestEnsureDemoFixtureUserErrors(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	t.Run("empty credentials", func(t *testing.T) {
		t.Parallel()
		_, err := ensureDemoFixtureUser(ctx, newSeedFakeIdentity(), demoFixtureUser{Email: " ", Password: ""})
		if err == nil || !strings.Contains(err.Error(), "email and password are required") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("ensure error", func(t *testing.T) {
		t.Parallel()
		want := errors.New("ensure failed")
		idp := newSeedFakeIdentity()
		idp.ensureUserAccountFn = func(context.Context, string, string, string) (identity.User, error) {
			return identity.User{}, want
		}
		_, err := ensureDemoFixtureUser(ctx, idp, demoFixtureUser{Email: "a@b.com", Password: "pw"})
		if err == nil || !errors.Is(err, want) {
			t.Fatalf("err = %v, want wrap of %v", err, want)
		}
	})

	t.Run("empty id loads by email", func(t *testing.T) {
		t.Parallel()
		idp := newSeedFakeIdentity()
		idp.ensureUserAccountFn = func(context.Context, string, string, string) (identity.User, error) {
			return identity.User{Email: "a@b.com"}, nil
		}
		idp.getUserByEmailFn = func(_ context.Context, email string) (identity.User, error) {
			return identity.User{ID: "loaded-id", Email: email}, nil
		}
		user, err := ensureDemoFixtureUser(ctx, idp, demoFixtureUser{Email: "a@b.com", Password: "pw", Name: "A"})
		if err != nil {
			t.Fatalf("ensureDemoFixtureUser: %v", err)
		}
		if user.ID != "loaded-id" {
			t.Fatalf("user.ID = %q, want loted-id", user.ID)
		}
	})

	t.Run("empty id load error", func(t *testing.T) {
		t.Parallel()
		want := errors.New("not found")
		idp := newSeedFakeIdentity()
		idp.ensureUserAccountFn = func(context.Context, string, string, string) (identity.User, error) {
			return identity.User{}, nil
		}
		idp.getUserByEmailFn = func(context.Context, string) (identity.User, error) {
			return identity.User{}, want
		}
		_, err := ensureDemoFixtureUser(ctx, idp, demoFixtureUser{Email: "a@b.com", Password: "pw"})
		if err == nil || !errors.Is(err, want) {
			t.Fatalf("err = %v, want wrap of %v", err, want)
		}
	})
}

func TestEnsureDemoOrgMembership(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	user := identity.User{ID: "u1", Email: "a@b.com"}

	t.Run("already member by user id", func(t *testing.T) {
		t.Parallel()
		idp := newSeedFakeIdentity()
		idp.listMembershipsFn = func(context.Context, string) ([]identity.Membership, error) {
			return []identity.Membership{{UserID: "u1", Email: "other@x.com"}}, nil
		}
		idp.addMemberFn = func(context.Context, string, string, []string, bool) (identity.Membership, error) {
			t.Fatal("AddOrganizationUserByIDAsAdmin must not run for existing member")
			return identity.Membership{}, nil
		}
		if err := ensureDemoOrgMembership(ctx, idp, "organization-1", user, nil, true); err != nil {
			t.Fatalf("ensureDemoOrgMembership: %v", err)
		}
	})

	t.Run("already member by email", func(t *testing.T) {
		t.Parallel()
		idp := newSeedFakeIdentity()
		idp.listMembershipsFn = func(context.Context, string) ([]identity.Membership, error) {
			return []identity.Membership{{UserID: "other", Email: "A@B.com"}}, nil
		}
		if err := ensureDemoOrgMembership(ctx, idp, "organization-1", user, nil, true); err != nil {
			t.Fatalf("ensureDemoOrgMembership: %v", err)
		}
	})

	t.Run("list error", func(t *testing.T) {
		t.Parallel()
		want := errors.New("list failed")
		idp := newSeedFakeIdentity()
		idp.listMembershipsFn = func(context.Context, string) ([]identity.Membership, error) {
			return nil, want
		}
		err := ensureDemoOrgMembership(ctx, idp, "organization-1", user, nil, true)
		if err == nil || !errors.Is(err, want) {
			t.Fatalf("err = %v, want wrap of %v", err, want)
		}
	})

	t.Run("add error", func(t *testing.T) {
		t.Parallel()
		want := errors.New("add failed")
		idp := newSeedFakeIdentity()
		idp.listMembershipsFn = func(context.Context, string) ([]identity.Membership, error) {
			return nil, nil
		}
		idp.addMemberFn = func(context.Context, string, string, []string, bool) (identity.Membership, error) {
			return identity.Membership{}, want
		}
		err := ensureDemoOrgMembership(ctx, idp, "organization-1", user, []string{"chemist"}, true)
		if err == nil || !errors.Is(err, want) {
			t.Fatalf("err = %v, want wrap of %v", err, want)
		}
	})
}

func TestSeedDemoIdentityFailureStubs(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	fixture := demoFixture{
		Orgs: []demoFixtureOrg{{Name: "Organization 1", Roles: []identity.Role{{Slug: "op", Name: "Op"}}}},
	}

	t.Run("lookup org generic error", func(t *testing.T) {
		t.Parallel()
		want := errors.New("lookup boom")
		idp := newSeedFakeIdentity()
		idp.getOrgBySlugFn = func(context.Context, string) (*identity.Org, error) {
			return nil, want
		}
		err := seedDemoIdentity(ctx, idp, fixture, false)
		if err == nil || !errors.Is(err, want) {
			t.Fatalf("err = %v, want wrap of %v", err, want)
		}
	})

	t.Run("create org error", func(t *testing.T) {
		t.Parallel()
		want := errors.New("create boom")
		idp := newSeedFakeIdentity()
		idp.createOrgFn = func(context.Context, string) (identity.Org, error) {
			return identity.Org{}, want
		}
		err := seedDemoIdentity(ctx, idp, fixture, false)
		if err == nil || !errors.Is(err, want) {
			t.Fatalf("err = %v, want wrap of %v", err, want)
		}
	})

	t.Run("delete org error on replace", func(t *testing.T) {
		t.Parallel()
		want := errors.New("delete boom")
		identity := newSeedFakeIdentity()
		identity.deleteOrgFn = func(context.Context, string) error {
			return want
		}
		err := seedDemoIdentity(ctx, identity, fixture, true)
		if err == nil || !errors.Is(err, want) {
			t.Fatalf("err = %v, want wrap of %v", err, want)
		}
	})
}

func TestSeedReplaceRewritesWhenMarkerPresent(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@attesta.com")
	t.Setenv("ADMIN_PASSWORD", "admin@attesta.com")

	store := taxonomy.NewMemoryStore()
	identity := newSeedFakeIdentity()
	dir := writeSeedTestConfigDir(t)
	deps := SeedDeps{
		Identity:  identity,
		Store:     store,
		ConfigDir: dir,
	}
	if err := seedFixtures(t.Context(), deps); err != nil {
		t.Fatalf("first Seed: %v", err)
	}
	edited := []taxonomy.Category{{Slug: "edited", Names: localized.Text{"en": "Edited"}, Icon: "weee", SortOrder: 1}}
	if err := store.Replace(t.Context(), edited, nil); err != nil {
		t.Fatalf("Replace: %v", err)
	}

	// Empty-only must no-op.
	if err := seedFixtures(t.Context(), deps); err != nil {
		t.Fatalf("empty-only Seed: %v", err)
	}
	kept, err := store.ListCategories(t.Context())
	if err != nil || len(kept) != 1 || kept[0].Slug != "edited" {
		t.Fatalf("empty-only Seed rewrote the taxonomy: %v err=%v", kept, err)
	}

	deps.Replace = true
	if err := seedFixtures(t.Context(), deps); err != nil {
		t.Fatalf("replace Seed: %v", err)
	}
	org, err := identity.GetOrganizationBySlug(t.Context(), demoFixtureMarkerOrgSlug)
	if err != nil {
		t.Fatalf("marker org after replace: %v", err)
	}
	if org.ID != demoFixtureMarkerOrgSlug {
		t.Fatalf("org ID = %q after replace", org.ID)
	}
	cats, err := store.ListCategories(t.Context())
	if err != nil || len(cats) != 1 || cats[0].Slug != "supply-chain" {
		t.Fatalf("categories after replace: %v err=%v", cats, err)
	}
}

type seedFakeIdentity struct {
	orgs         map[string]identity.Org
	usersByEmail map[string]identity.User
	usersByID    map[string]identity.User
	memberships  map[string][]identity.Membership
	nextUser     int

	getOrgBySlugFn      func(ctx context.Context, slug string) (*identity.Org, error)
	createOrgFn         func(ctx context.Context, name string) (identity.Org, error)
	deleteOrgFn         func(ctx context.Context, orgSlug string) error
	ensureUserAccountFn func(ctx context.Context, email, password, name string) (identity.User, error)
	getUserByEmailFn    func(ctx context.Context, email string) (identity.User, error)
	listMembershipsFn   func(ctx context.Context, orgSlug string) ([]identity.Membership, error)
	addMemberFn         func(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error)
}

var _ seedIdentity = (*seedFakeIdentity)(nil)

func newSeedFakeIdentity() *seedFakeIdentity {
	return &seedFakeIdentity{
		orgs:         map[string]identity.Org{},
		usersByEmail: map[string]identity.User{},
		usersByID:    map[string]identity.User{},
		memberships:  map[string][]identity.Membership{},
	}
}

func (s *seedFakeIdentity) GetOrganizationBySlug(ctx context.Context, slug string) (*identity.Org, error) {
	if s.getOrgBySlugFn != nil {
		return s.getOrgBySlugFn(ctx, slug)
	}
	org, ok := s.orgs[slug]
	if !ok {
		return nil, identity.ErrNotFound
	}
	cp := org
	return &cp, nil
}

func (s *seedFakeIdentity) CreateOrganizationAsAdmin(ctx context.Context, name string) (identity.Org, error) {
	if s.createOrgFn != nil {
		return s.createOrgFn(ctx, name)
	}
	slug := slug.From(name)
	id := slug
	org := identity.Org{ID: id, Slug: slug, Name: strings.TrimSpace(name), Roles: []identity.Role{{Slug: "operator", Name: "Operator", Palette: identity.DefaultPalette("Operator")}}}
	s.orgs[slug] = org
	return org, nil
}

func (s *seedFakeIdentity) UpdateOrganizationAsAdmin(_ context.Context, currentSlug, name, _ string, roles []identity.Role) (identity.Org, error) {
	org, ok := s.orgs[currentSlug]
	if !ok {
		return identity.Org{}, identity.ErrNotFound
	}
	org.Name = strings.TrimSpace(name)
	org.Slug = slug.From(name)
	org.Roles = append([]identity.Role(nil), roles...)
	delete(s.orgs, currentSlug)
	s.orgs[org.Slug] = org
	return org, nil
}

func (s *seedFakeIdentity) DeleteOrganizationAsAdmin(ctx context.Context, orgSlug string) error {
	if s.deleteOrgFn != nil {
		return s.deleteOrgFn(ctx, orgSlug)
	}
	delete(s.orgs, orgSlug)
	delete(s.memberships, orgSlug)
	return nil
}

func (s *seedFakeIdentity) EnsureUserAccount(ctx context.Context, email, password, name string) (identity.User, error) {
	if s.ensureUserAccountFn != nil {
		return s.ensureUserAccountFn(ctx, email, password, name)
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || strings.TrimSpace(password) == "" {
		return identity.User{}, nil
	}
	if user, ok := s.usersByEmail[email]; ok {
		return user, nil
	}
	_ = name
	s.nextUser++
	id := "user-" + strings.ReplaceAll(email, "@", "-")
	if strings.Contains(email, "platform_admin") {
		id = "user-platform-admin"
	}
	user := identity.User{ID: id, Email: email}
	s.putUser(user)
	return user, nil
}

func (s *seedFakeIdentity) GetUserByEmail(ctx context.Context, email string) (identity.User, error) {
	if s.getUserByEmailFn != nil {
		return s.getUserByEmailFn(ctx, email)
	}
	user, ok := s.usersByEmail[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return identity.User{}, identity.ErrNotFound
	}
	return user, nil
}

func (s *seedFakeIdentity) UpdateEmailVerification(_ context.Context, userID string, verified bool) error {
	user, ok := s.usersByID[userID]
	if !ok {
		return identity.ErrNotFound
	}
	user.EmailVerified = verified
	s.putUser(user)
	return nil
}

func (s *seedFakeIdentity) AddOrganizationUserByIDAsAdmin(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
	if s.addMemberFn != nil {
		return s.addMemberFn(ctx, orgSlug, userID, roleSlugs, isOrgAdmin)
	}
	if _, ok := s.orgs[orgSlug]; !ok {
		return identity.Membership{}, identity.ErrNotFound
	}
	user, ok := s.usersByID[userID]
	if !ok {
		return identity.Membership{}, identity.ErrNotFound
	}
	m := identity.Membership{
		ID:         "m-" + userID + "-" + orgSlug,
		TeamID:     s.orgs[orgSlug].ID,
		OrgSlug:    orgSlug,
		UserID:     userID,
		Email:      user.Email,
		RoleSlugs:  append([]string(nil), roleSlugs...),
		IsOrgAdmin: isOrgAdmin,
		Confirmed:  true,
	}
	s.memberships[orgSlug] = append(s.memberships[orgSlug], m)
	return m, nil
}

func (s *seedFakeIdentity) ListOrganizationMemberships(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
	if s.listMembershipsFn != nil {
		return s.listMembershipsFn(ctx, orgSlug)
	}
	return append([]identity.Membership(nil), s.memberships[orgSlug]...), nil
}

func (s *seedFakeIdentity) SetUserRoles(_ context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
	user, ok := s.usersByID[target.ID]
	if !ok {
		return identity.User{}, identity.ErrNotFound
	}
	user.RoleSlugs = append([]string(nil), roleSlugs...)
	user.IsOrgAdmin = isOrgAdmin
	s.putUser(user)
	return user, nil
}

func (s *seedFakeIdentity) putUser(user identity.User) {
	s.usersByID[user.ID] = user
	s.usersByEmail[strings.ToLower(strings.TrimSpace(user.Email))] = user
}

func writeSeedTestConfigDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	taxonomy := `categories:
  - slug: supply-chain
    name: {en: Supply Chain}
    icon: batch-traceability
    sortOrder: 1
    subCategories:
      - slug: procurement
        name: {en: Procurement}
        icon: procurement-workflow
        sortOrder: 1
`
	if err := os.WriteFile(filepath.Join(dir, "categories.yaml"), []byte(taxonomy), 0o644); err != nil {
		t.Fatalf("write categories: %v", err)
	}
	return dir
}

func fixtureVersion(t *testing.T) string {
	t.Helper()
	cfg, err := org.LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Version
}

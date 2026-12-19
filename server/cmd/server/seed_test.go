package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func TestSeedEmptyOnlyNoopsWhenMarkerOrgExists(t *testing.T) {
	store := NewMemoryStore()
	identityCalls := 0
	identity := &fakeIdentityStore{
		getOrganizationBySlugFunc: func(_ context.Context, slug string) (*IdentityOrg, error) {
			identityCalls++
			if slug != demoFixtureMarkerOrgSlug {
				t.Fatalf("marker lookup slug = %q, want %q", slug, demoFixtureMarkerOrgSlug)
			}
			return &IdentityOrg{ID: demoFixtureMarkerOrgSlug, Slug: demoFixtureMarkerOrgSlug, Name: "Organization 1"}, nil
		},
		ensurePlatformAdminAccountFunc: func(context.Context, string, string) error {
			t.Fatal("empty-only must not touch identity writes")
			return nil
		},
		createOrganizationAsAdminFunc: func(context.Context, string) (IdentityOrg, error) {
			t.Fatal("empty-only must not create organizations")
			return IdentityOrg{}, nil
		},
	}

	err := Seed(t.Context(), SeedDeps{
		Identity: identity,
		Store:    store,
	})
	if err != nil {
		t.Fatalf("Seed: %v", err)
	}
	if identityCalls != 1 {
		t.Fatalf("marker lookups = %d, want 1", identityCalls)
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

	store := NewMemoryStore()
	identity := newSeedFakeIdentity()
	dir := writeSeedTestConfigDir(t)

	err := Seed(t.Context(), SeedDeps{
		Identity:  identity,
		Store:     store,
		ConfigDir: dir,
		RNG:       &fixedCatalogRNG{n: 1},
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
			t.Fatalf("%s IsOrgAdmin = %v, want %v (labels=%v)", email, user.IsOrgAdmin, wantAdmin, user.Labels)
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
	identity := newSeedFakeIdentity()
	fixture := demoFixture{
		Orgs: []demoFixtureOrg{{
			Name:  "Feragame",
			Roles: []IdentityRole{{Slug: "logistic", Name: "Logistic"}},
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
	if err := seedDemoIdentity(ctx, identity, fixture, false); err != nil {
		t.Fatalf("seedDemoIdentity: %v", err)
	}
	user, err := identity.GetUserByEmail(ctx, demoLogisticUserEmail)
	if err != nil {
		t.Fatalf("GetUserByEmail: %v", err)
	}
	if user.IsOrgAdmin {
		t.Fatalf("operator must not be org-admin, labels=%v", user.Labels)
	}
	memberships, err := identity.ListOrganizationMemberships(ctx, demoFeragameOrgSlug)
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
	if err := Seed(t.Context(), SeedDeps{
		Identity:   newSeedFakeIdentity(),
		Store:      NewMemoryStore(),
		ConfigDir:  dir,
		RNG:        &fixedCatalogRNG{n: 1},
		Replace:    true,
		OrgDomains: domains,
		OrgConfigs: configs,
		OrgDPPs:    passports,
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
	if version != org.DefaultFixtureVersion {
		t.Fatalf("active = %q", version)
	}
}

func TestSeedPopulatesTaxonomyCatalogAndInstances(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@attesta.com")
	t.Setenv("ADMIN_PASSWORD", "admin@attesta.com")

	store := NewMemoryStore()
	dir := writeSeedTestConfigDir(t)
	if err := Seed(t.Context(), SeedDeps{
		Identity:  newSeedFakeIdentity(),
		Store:     store,
		ConfigDir: dir,
		RNG:       &fixedCatalogRNG{n: 1},
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	cats, err := store.ListCategories(t.Context())
	if err != nil || len(cats) == 0 {
		t.Fatalf("categories=%v err=%v", cats, err)
	}
	streams, err := store.ListFormataBuilderStreams(t.Context())
	if err != nil || len(streams) == 0 {
		t.Fatalf("streams=%v err=%v", streams, err)
	}
	server := &Server{store: store, configDir: dir}
	catalog, err := server.workflowCatalog()
	if err != nil || len(catalog) == 0 {
		t.Fatalf("catalog=%v err=%v", catalog, err)
	}
	var processCount int
	for key := range catalog {
		procs, listErr := store.ListRecentProcessesByWorkflow(t.Context(), key, 100)
		if listErr != nil {
			t.Fatalf("ListRecentProcessesByWorkflow %s: %v", key, listErr)
		}
		processCount += len(procs)
	}
	if processCount == 0 {
		t.Fatal("expected seeded process instances")
	}
}

func TestSeedLeavesEveryFifthStreamEmpty(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@attesta.com")
	t.Setenv("ADMIN_PASSWORD", "admin@attesta.com")

	store := NewMemoryStore()
	dir := writeSeedTestConfigDirWithLeaves(t, 5)
	if err := Seed(t.Context(), SeedDeps{
		Identity:  newSeedFakeIdentity(),
		Store:     store,
		ConfigDir: dir,
		RNG:       &fixedCatalogRNG{n: 0}, // 1 stream per leaf → 5 sorted keys
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	server := &Server{store: store, configDir: dir}
	catalog, err := server.workflowCatalog()
	if err != nil {
		t.Fatalf("workflowCatalog: %v", err)
	}
	if len(catalog) != 5 {
		t.Fatalf("catalog size = %d, want 5", len(catalog))
	}

	var empty, seeded int
	for key := range catalog {
		procs, listErr := store.ListRecentProcessesByWorkflow(t.Context(), key, 0)
		if listErr != nil {
			t.Fatalf("ListRecentProcessesByWorkflow %s: %v", key, listErr)
		}
		switch len(procs) {
		case 0:
			empty++
		case 8:
			seeded++
		default:
			t.Fatalf("%s instances = %d, want 0 or 8", key, len(procs))
		}
	}
	if empty != 1 || seeded != 4 {
		t.Fatalf("empty=%d seeded=%d, want empty=1 seeded=4", empty, seeded)
	}
}

func TestSeedErrorsOnMissingTaxonomyFile(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@attesta.com")
	t.Setenv("ADMIN_PASSWORD", "admin@attesta.com")

	dir := writeSeedTestConfigDir(t)
	err := Seed(t.Context(), SeedDeps{
		Identity:       newSeedFakeIdentity(),
		Store:          NewMemoryStore(),
		ConfigDir:      dir,
		CategoriesPath: filepath.Join(t.TempDir(), "missing.yaml"),
		RNG:            &fixedCatalogRNG{n: 1},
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

func TestSeedPlanFromArgs(t *testing.T) {
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	// 23:30 UTC on 2026-12-14 is already the 15th in Rome.
	now := time.Date(2026, 12, 14, 23, 30, 0, 0, time.UTC)
	span := func(p *org.FeragameSeedPlanParams) string {
		return p.From.In(rome).Format(time.DateOnly) + ".." + p.To.In(rome).Format(time.DateOnly)
	}

	t.Run("empty-only default is a short window ending on the plant day of now", func(t *testing.T) {
		p, matrix, err := seedPlanFromArgs(nil, org.SeedTargetBoth, false, now)
		if err != nil || p == nil || matrix {
			t.Fatalf("plan = %v, matrix=%v, %v", p, matrix, err)
		}
		if got := span(p); got != "2026-12-13..2026-12-15" {
			t.Fatalf("span = %s", got)
		}
		if p.RNG != org.DefaultSeedRNG {
			t.Fatalf("RNG = %d, want default %d", p.RNG, org.DefaultSeedRNG)
		}
	})

	cases := []struct {
		name    string
		args    []string
		target  org.SeedTarget
		replace bool
		want    string
		wantRNG uint64
	}{
		{"space form", []string{"--feragame-domain", "--days", "7", "--rng", "9", "--to", "2026-11-22"}, org.SeedTargetFeragameDomain, false, "2026-11-16..2026-11-22", 9},
		{"equals form", []string{"--feragame-full", "--days=7", "--rng=9", "--to=2026-11-22"}, org.SeedTargetFeragameFull, false, "2026-11-16..2026-11-22", 9},
		{"replace accepts flags", []string{"--replace", "--days", "3"}, org.SeedTargetBoth, true, "2026-12-13..2026-12-15", org.DefaultSeedRNG},
		{"domain without flags is the short default", []string{"--feragame-domain"}, org.SeedTargetFeragameDomain, false, "2026-12-13..2026-12-15", org.DefaultSeedRNG},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, matrix, err := seedPlanFromArgs(tc.args, tc.target, tc.replace, now)
			if err != nil || p == nil || matrix {
				t.Fatalf("plan = %v, matrix=%v, %v", p, matrix, err)
			}
			if got := span(p); got != tc.want {
				t.Fatalf("span = %s, want %s", got, tc.want)
			}
			if p.RNG != tc.wantRNG {
				t.Fatalf("RNG = %d, want %d", p.RNG, tc.wantRNG)
			}
		})
	}

	t.Run("days 0 is the matrix", func(t *testing.T) {
		for _, args := range [][]string{
			{"--feragame-domain", "--days", "0"},
			{"--feragame-domain", "--days=0", "--to", "2026-11-22", "--rng", "4"},
		} {
			p, matrix, err := seedPlanFromArgs(args, org.SeedTargetFeragameDomain, false, now)
			if err != nil || p != nil || !matrix {
				t.Fatalf("%v: plan=%v matrix=%v err=%v; want nil, true, nil", args, p, matrix, err)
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
			if _, _, err := seedPlanFromArgs(tc.args, tc.target, false, now); err == nil {
				t.Fatalf("%v: expected error", tc.args)
			}
		}
	})

	t.Run("config and identity never stage", func(t *testing.T) {
		for _, target := range []org.SeedTarget{org.SeedTargetFeragameConfig, org.SeedTargetFeragameIdentity} {
			p, matrix, err := seedPlanFromArgs(nil, target, false, now)
			if p != nil || matrix || err != nil {
				t.Fatalf("target %v = %v, %v, %v; want nil, false, nil", target, p, matrix, err)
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
			if _, _, err := seedPlanFromArgs(args, org.SeedTargetFeragameDomain, false, now); err == nil {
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

	if err := Seed(t.Context(), SeedDeps{
		OrgConfigs: configs,
		OrgDomains: domains,
		OrgDPPs:    passports,
		OrgTarget:  org.SeedTargetFeragameConfig,
		KeepDomain: true,
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	version, err := configs.ActiveVersion(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if version != org.DefaultFixtureVersion {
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

func TestSeedFeragameConfigWipesDomainSkipsIdentityAndFormata(t *testing.T) {
	store := NewMemoryStore()
	identity := newSeedFakeIdentity()
	identity.orgs[demoFixtureMarkerOrgSlug] = IdentityOrg{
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

	identity.deleteOrgFn = func(_ context.Context, orgSlug string) error {
		t.Fatalf("feragame-config must not touch Appwrite (delete %s)", orgSlug)
		return nil
	}

	if err := Seed(t.Context(), SeedDeps{
		Identity:   identity,
		Store:      store,
		OrgDomains: domains,
		OrgConfigs: configs,
		OrgDPPs:    passports,
		OrgTarget:  org.SeedTargetFeragameConfig,
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	if _, err := identity.GetOrganizationBySlug(t.Context(), demoFeragameOrgSlug); !errors.Is(err, ErrIdentityNotFound) {
		t.Fatalf("feragame Appwrite org must not be created: %v", err)
	}
	cats, err := store.ListCategories(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 0 {
		t.Fatalf("Formata taxonomy must be skipped: %d categories", len(cats))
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
	store := NewMemoryStore()
	identity := newSeedFakeIdentity()
	domains := org.NewMemoryDomainStore()
	configs := org.NewMemoryConfigStore()
	passports := org.NewMemoryDPPStore()
	marker := org.EmptyDomain()
	marker.Entities = map[string]org.EntityMap{"lot": {"L1": {"client": "NO"}}}
	marker.Submissions = []org.Submission{{JobID: "intake", TaskID: "register"}}
	if err := domains.Put(t.Context(), org.FeragameScope(), marker); err != nil {
		t.Fatal(err)
	}

	identity.deleteOrgFn = func(_ context.Context, orgSlug string) error {
		t.Fatalf("feragame-domain must not touch Appwrite (delete %s)", orgSlug)
		return nil
	}

	if err := Seed(t.Context(), SeedDeps{
		Identity:   identity,
		Store:      store,
		OrgDomains: domains,
		OrgConfigs: configs,
		OrgDPPs:    passports,
		OrgTarget:  org.SeedTargetFeragameDomain,
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	if _, err := identity.GetOrganizationBySlug(t.Context(), demoFeragameOrgSlug); !errors.Is(err, ErrIdentityNotFound) {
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
	plan, err := org.FeragameSeedPlan(7, time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC), org.DefaultSeedRNG)
	if err != nil {
		t.Fatal(err)
	}
	domains := org.NewMemoryDomainStore()
	if err := Seed(t.Context(), SeedDeps{
		OrgDomains: domains,
		OrgConfigs: org.NewMemoryConfigStore(),
		OrgDPPs:    org.NewMemoryDPPStore(),
		OrgTarget:  org.SeedTargetFeragameDomain,
		Plan:       plan,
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
	if err := Seed(t.Context(), SeedDeps{
		OrgDomains: domains,
		OrgConfigs: org.NewMemoryConfigStore(),
		OrgDPPs:    org.NewMemoryDPPStore(),
		OrgTarget:  org.SeedTargetFeragameDomain,
		Matrix:     true,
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

func TestSeedFeragameIdentityHardResetsIdentityWipesDomainSkipsFormata(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@attesta.com")
	t.Setenv("ADMIN_PASSWORD", "admin@attesta.com")

	store := NewMemoryStore()
	identity := newSeedFakeIdentity()
	// Marker org present — full-stack empty-only would no-op; Feragame identity must still run.
	identity.orgs[demoFixtureMarkerOrgSlug] = IdentityOrg{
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
	identity.deleteOrgFn = func(_ context.Context, orgSlug string) error {
		if orgSlug == demoFeragameOrgSlug {
			deleted = true
		}
		if orgSlug == demoFixtureMarkerOrgSlug {
			t.Fatal("feragame-identity must not delete organization-1")
		}
		delete(identity.orgs, orgSlug)
		delete(identity.memberships, orgSlug)
		return nil
	}

	if err := Seed(t.Context(), SeedDeps{
		Identity:   identity,
		Store:      store,
		OrgDomains: domains,
		OrgConfigs: configs,
		OrgDPPs:    passports,
		OrgTarget:  org.SeedTargetFeragameIdentity,
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	if !deleted {
		t.Fatal("expected Feragame org hard delete")
	}
	if _, err := identity.GetOrganizationBySlug(t.Context(), demoFeragameOrgSlug); err != nil {
		t.Fatalf("feragame org missing: %v", err)
	}
	if _, err := identity.GetOrganizationBySlug(t.Context(), "organization-2"); !errors.Is(err, ErrIdentityNotFound) {
		t.Fatalf("orgs 1–3 must not be created: %v", err)
	}
	cats, err := store.ListCategories(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 0 {
		t.Fatalf("Formata taxonomy must be skipped: %d categories", len(cats))
	}
	version, err := configs.ActiveVersion(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if version != org.DefaultFixtureVersion {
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
		if _, err := identity.GetUserByEmail(t.Context(), email); err != nil {
			t.Fatalf("org user %s: %v", email, err)
		}
	}
}

func TestSeedFeragameFullHardResetsAndStages(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@attesta.com")
	t.Setenv("ADMIN_PASSWORD", "admin@attesta.com")

	store := NewMemoryStore()
	identity := newSeedFakeIdentity()
	identity.orgs[demoFixtureMarkerOrgSlug] = IdentityOrg{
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
	identity.deleteOrgFn = func(_ context.Context, orgSlug string) error {
		if orgSlug == demoFeragameOrgSlug {
			deleted = true
		}
		if orgSlug == demoFixtureMarkerOrgSlug {
			t.Fatal("feragame-full must not delete organization-1")
		}
		delete(identity.orgs, orgSlug)
		delete(identity.memberships, orgSlug)
		return nil
	}

	if err := Seed(t.Context(), SeedDeps{
		Identity:   identity,
		Store:      store,
		OrgDomains: domains,
		OrgConfigs: configs,
		OrgDPPs:    passports,
		OrgTarget:  org.SeedTargetFeragameFull,
	}); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	if !deleted {
		t.Fatal("expected Feragame org hard delete")
	}
	if _, err := identity.GetOrganizationBySlug(t.Context(), demoFeragameOrgSlug); err != nil {
		t.Fatalf("feragame org missing: %v", err)
	}
	if _, err := identity.GetOrganizationBySlug(t.Context(), "organization-2"); !errors.Is(err, ErrIdentityNotFound) {
		t.Fatalf("orgs 1–3 must not be created: %v", err)
	}
	cats, err := store.ListCategories(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 0 {
		t.Fatalf("Formata taxonomy must be skipped: %d categories", len(cats))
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
	if version != org.DefaultFixtureVersion {
		t.Fatalf("active = %q", version)
	}
}

func TestSeedFeragameIdentityRequiresIdentityAndLivingStores(t *testing.T) {
	err := Seed(t.Context(), SeedDeps{
		OrgDomains: org.NewMemoryDomainStore(),
		OrgConfigs: org.NewMemoryConfigStore(),
		OrgTarget:  org.SeedTargetFeragameIdentity,
	})
	if err == nil || !strings.Contains(err.Error(), "identity is required") {
		t.Fatalf("err = %v, want identity required", err)
	}
	err = Seed(t.Context(), SeedDeps{
		Identity:   newSeedFakeIdentity(),
		OrgDomains: org.NewMemoryDomainStore(),
		OrgTarget:  org.SeedTargetFeragameIdentity,
	})
	if err == nil || !strings.Contains(err.Error(), "org config store required") {
		t.Fatalf("err = %v, want org config required", err)
	}
	err = Seed(t.Context(), SeedDeps{
		Identity:   newSeedFakeIdentity(),
		OrgConfigs: org.NewMemoryConfigStore(),
		OrgTarget:  org.SeedTargetFeragameIdentity,
	})
	if err == nil || !strings.Contains(err.Error(), "org domain store required") {
		t.Fatalf("err = %v, want org domain required", err)
	}
}

func TestAppwriteIdentityFromEnvRequiresEnv(t *testing.T) {
	t.Setenv("APPWRITE_ENDPOINT", "")
	t.Setenv("APPWRITE_PROJECT_ID", "")
	t.Setenv("APPWRITE_API_KEY", "")
	if _, err := appwriteIdentityFromEnv(appwriteIdentityFromEnvOptions{RequireAll: true}); err == nil {
		t.Fatal("expected missing env error")
	}
}

func TestAppwriteIdentityFromCredentialsRequiresAll(t *testing.T) {
	t.Parallel()
	if _, err := appwriteIdentityFromCredentials(appwriteRuntimeCredentials{}, appwriteIdentityFromEnvOptions{RequireAll: true}); err == nil {
		t.Fatal("expected missing credentials error")
	}
	identity, err := appwriteIdentityFromCredentials(appwriteRuntimeCredentials{
		Endpoint:  "http://appwrite/v1",
		ProjectID: "attesta",
		APIKey:    "key",
	}, appwriteIdentityFromEnvOptions{RequireAll: true})
	if err != nil {
		t.Fatalf("appwriteIdentityFromCredentials: %v", err)
	}
	if identity == nil {
		t.Fatal("expected identity")
	}
}

func TestSeedRequiresIdentityAndStore(t *testing.T) {
	t.Parallel()
	if err := Seed(t.Context(), SeedDeps{Store: NewMemoryStore()}); err == nil || !strings.Contains(err.Error(), "identity is required") {
		t.Fatalf("err = %v, want identity required", err)
	}
	if err := Seed(t.Context(), SeedDeps{Identity: newSeedFakeIdentity()}); err == nil || !strings.Contains(err.Error(), "store is required") {
		t.Fatalf("err = %v, want store required", err)
	}
}

func TestSeedCanceledContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := Seed(ctx, SeedDeps{Identity: newSeedFakeIdentity(), Store: NewMemoryStore()})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestSeedMarkerLookupGenericError(t *testing.T) {
	t.Parallel()
	want := errors.New("appwrite timeout")
	identity := &fakeIdentityStore{
		getOrganizationBySlugFunc: func(context.Context, string) (*IdentityOrg, error) {
			return nil, want
		},
	}
	err := Seed(t.Context(), SeedDeps{Identity: identity, Store: NewMemoryStore()})
	if err == nil || !strings.Contains(err.Error(), "marker org lookup") {
		t.Fatalf("err = %v, want marker org lookup wrap", err)
	}
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want wrap of %v", err, want)
	}
}

func TestSeedFixtureEmptyConfigDirNilRNGAndNow(t *testing.T) {
	dir := writeSeedTestConfigDir(t)
	fixed := time.Date(2026, 3, 1, 15, 30, 0, 0, time.UTC)
	err := Seed(t.Context(), SeedDeps{
		Identity:       newSeedFakeIdentity(),
		Store:          NewMemoryStore(),
		ConfigDir:      "",
		CategoriesPath: filepath.Join(dir, "categories.yaml"),
		Fixture:        &demoFixture{},
		RNG:            nil,
		Now:            func() time.Time { return fixed },
	})
	// Empty ConfigDir becomes "config"; taxonomy uses CategoriesPath, then catalog fails.
	if err == nil || !strings.Contains(err.Error(), "catalog streams") {
		t.Fatalf("err = %v, want catalog streams failure after empty ConfigDir", err)
	}
}

func TestSeedCustomFixtureNowAndNilRNGSucceeds(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "")
	t.Setenv("ADMIN_PASSWORD", "")

	store := NewMemoryStore()
	dir := writeSeedTestConfigDir(t)
	fixed := time.Date(2026, 4, 2, 10, 0, 0, 0, time.UTC)
	fixture := demoFixture{
		Orgs: []demoFixtureOrg{{
			Name:  "Organization 1",
			Roles: []IdentityRole{{Slug: "chemist", Name: "Chemist", Palette: "blue"}},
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
	if err := Seed(t.Context(), SeedDeps{
		Identity:  newSeedFakeIdentity(),
		Store:     store,
		ConfigDir: dir,
		Fixture:   &fixture,
		RNG:       nil,
		Now:       func() time.Time { return fixed },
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
		identity := newSeedFakeIdentity()
		identity.ensureUserAccountFn = func(context.Context, string, string, string) (IdentityUser, error) {
			return IdentityUser{}, want
		}
		_, err := ensureDemoFixtureUser(ctx, identity, demoFixtureUser{Email: "a@b.com", Password: "pw"})
		if err == nil || !errors.Is(err, want) {
			t.Fatalf("err = %v, want wrap of %v", err, want)
		}
	})

	t.Run("empty id loads by email", func(t *testing.T) {
		t.Parallel()
		identity := newSeedFakeIdentity()
		identity.ensureUserAccountFn = func(context.Context, string, string, string) (IdentityUser, error) {
			return IdentityUser{Email: "a@b.com"}, nil
		}
		identity.getUserByEmailFn = func(_ context.Context, email string) (IdentityUser, error) {
			return IdentityUser{ID: "loaded-id", Email: email}, nil
		}
		user, err := ensureDemoFixtureUser(ctx, identity, demoFixtureUser{Email: "a@b.com", Password: "pw", Name: "A"})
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
		identity := newSeedFakeIdentity()
		identity.ensureUserAccountFn = func(context.Context, string, string, string) (IdentityUser, error) {
			return IdentityUser{}, nil
		}
		identity.getUserByEmailFn = func(context.Context, string) (IdentityUser, error) {
			return IdentityUser{}, want
		}
		_, err := ensureDemoFixtureUser(ctx, identity, demoFixtureUser{Email: "a@b.com", Password: "pw"})
		if err == nil || !errors.Is(err, want) {
			t.Fatalf("err = %v, want wrap of %v", err, want)
		}
	})
}

func TestEnsureDemoOrgMembership(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	user := IdentityUser{ID: "u1", Email: "a@b.com"}

	t.Run("already member by user id", func(t *testing.T) {
		t.Parallel()
		identity := newSeedFakeIdentity()
		identity.listMembershipsFn = func(context.Context, string) ([]IdentityMembership, error) {
			return []IdentityMembership{{UserID: "u1", Email: "other@x.com"}}, nil
		}
		identity.addMemberFn = func(context.Context, string, string, []string, bool) (IdentityMembership, error) {
			t.Fatal("AddOrganizationUserByIDAsAdmin must not run for existing member")
			return IdentityMembership{}, nil
		}
		if err := ensureDemoOrgMembership(ctx, identity, "organization-1", user, nil, true); err != nil {
			t.Fatalf("ensureDemoOrgMembership: %v", err)
		}
	})

	t.Run("already member by email", func(t *testing.T) {
		t.Parallel()
		identity := newSeedFakeIdentity()
		identity.listMembershipsFn = func(context.Context, string) ([]IdentityMembership, error) {
			return []IdentityMembership{{UserID: "other", Email: "A@B.com"}}, nil
		}
		if err := ensureDemoOrgMembership(ctx, identity, "organization-1", user, nil, true); err != nil {
			t.Fatalf("ensureDemoOrgMembership: %v", err)
		}
	})

	t.Run("list error", func(t *testing.T) {
		t.Parallel()
		want := errors.New("list failed")
		identity := newSeedFakeIdentity()
		identity.listMembershipsFn = func(context.Context, string) ([]IdentityMembership, error) {
			return nil, want
		}
		err := ensureDemoOrgMembership(ctx, identity, "organization-1", user, nil, true)
		if err == nil || !errors.Is(err, want) {
			t.Fatalf("err = %v, want wrap of %v", err, want)
		}
	})

	t.Run("add error", func(t *testing.T) {
		t.Parallel()
		want := errors.New("add failed")
		identity := newSeedFakeIdentity()
		identity.listMembershipsFn = func(context.Context, string) ([]IdentityMembership, error) {
			return nil, nil
		}
		identity.addMemberFn = func(context.Context, string, string, []string, bool) (IdentityMembership, error) {
			return IdentityMembership{}, want
		}
		err := ensureDemoOrgMembership(ctx, identity, "organization-1", user, []string{"chemist"}, true)
		if err == nil || !errors.Is(err, want) {
			t.Fatalf("err = %v, want wrap of %v", err, want)
		}
	})
}

func TestSeedDemoIdentityFailureStubs(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	fixture := demoFixture{
		Orgs: []demoFixtureOrg{{Name: "Organization 1", Roles: []IdentityRole{{Slug: "op", Name: "Op"}}}},
	}

	t.Run("lookup org generic error", func(t *testing.T) {
		t.Parallel()
		want := errors.New("lookup boom")
		identity := newSeedFakeIdentity()
		identity.getOrgBySlugFn = func(context.Context, string) (*IdentityOrg, error) {
			return nil, want
		}
		err := seedDemoIdentity(ctx, identity, fixture, false)
		if err == nil || !errors.Is(err, want) {
			t.Fatalf("err = %v, want wrap of %v", err, want)
		}
	})

	t.Run("create org error", func(t *testing.T) {
		t.Parallel()
		want := errors.New("create boom")
		identity := newSeedFakeIdentity()
		identity.createOrgFn = func(context.Context, string) (IdentityOrg, error) {
			return IdentityOrg{}, want
		}
		err := seedDemoIdentity(ctx, identity, fixture, false)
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

	store := NewMemoryStore()
	identity := newSeedFakeIdentity()
	dir := writeSeedTestConfigDir(t)
	deps := SeedDeps{
		Identity:  identity,
		Store:     store,
		ConfigDir: dir,
		RNG:       &fixedCatalogRNG{n: 1},
	}
	if err := Seed(t.Context(), deps); err != nil {
		t.Fatalf("first Seed: %v", err)
	}
	firstStreams, _ := store.ListFormataBuilderStreams(t.Context())
	if len(firstStreams) == 0 {
		t.Fatal("expected streams after first seed")
	}

	// Empty-only must no-op.
	if err := Seed(t.Context(), deps); err != nil {
		t.Fatalf("empty-only Seed: %v", err)
	}

	deps.Replace = true
	deps.RNG = &fixedCatalogRNG{n: 0}
	if err := Seed(t.Context(), deps); err != nil {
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
	if err != nil || len(cats) == 0 {
		t.Fatalf("categories after replace: %v err=%v", cats, err)
	}
}

type seedFakeIdentity struct {
	orgs         map[string]IdentityOrg
	usersByEmail map[string]IdentityUser
	usersByID    map[string]IdentityUser
	memberships  map[string][]IdentityMembership
	nextUser     int

	getOrgBySlugFn      func(ctx context.Context, slug string) (*IdentityOrg, error)
	createOrgFn         func(ctx context.Context, name string) (IdentityOrg, error)
	deleteOrgFn         func(ctx context.Context, orgSlug string) error
	ensureUserAccountFn func(ctx context.Context, email, password, name string) (IdentityUser, error)
	getUserByEmailFn    func(ctx context.Context, email string) (IdentityUser, error)
	listMembershipsFn   func(ctx context.Context, orgSlug string) ([]IdentityMembership, error)
	addMemberFn         func(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (IdentityMembership, error)
}

var _ seedIdentity = (*seedFakeIdentity)(nil)

func newSeedFakeIdentity() *seedFakeIdentity {
	return &seedFakeIdentity{
		orgs:         map[string]IdentityOrg{},
		usersByEmail: map[string]IdentityUser{},
		usersByID:    map[string]IdentityUser{},
		memberships:  map[string][]IdentityMembership{},
	}
}

func (s *seedFakeIdentity) GetOrganizationBySlug(ctx context.Context, slug string) (*IdentityOrg, error) {
	if s.getOrgBySlugFn != nil {
		return s.getOrgBySlugFn(ctx, slug)
	}
	org, ok := s.orgs[slug]
	if !ok {
		return nil, ErrIdentityNotFound
	}
	cp := org
	return &cp, nil
}

func (s *seedFakeIdentity) CreateOrganizationAsAdmin(ctx context.Context, name string) (IdentityOrg, error) {
	if s.createOrgFn != nil {
		return s.createOrgFn(ctx, name)
	}
	slug := canonifySlug(name)
	id := appwriteTeamIDFromSlug(slug)
	org := IdentityOrg{ID: id, Slug: slug, Name: strings.TrimSpace(name), Roles: []IdentityRole{defaultOperatorCatalogRole()}}
	s.orgs[slug] = org
	return org, nil
}

func (s *seedFakeIdentity) UpdateOrganizationAsAdmin(_ context.Context, currentSlug, name, _ string, roles []IdentityRole) (IdentityOrg, error) {
	org, ok := s.orgs[currentSlug]
	if !ok {
		return IdentityOrg{}, ErrIdentityNotFound
	}
	org.Name = strings.TrimSpace(name)
	org.Slug = canonifySlug(name)
	org.Roles = append([]IdentityRole(nil), roles...)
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

func (s *seedFakeIdentity) EnsureUserAccount(ctx context.Context, email, password, name string) (IdentityUser, error) {
	if s.ensureUserAccountFn != nil {
		return s.ensureUserAccountFn(ctx, email, password, name)
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || strings.TrimSpace(password) == "" {
		return IdentityUser{}, nil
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
	user := IdentityUser{ID: id, Email: email}
	s.putUser(user)
	return user, nil
}

func (s *seedFakeIdentity) GetUserByEmail(ctx context.Context, email string) (IdentityUser, error) {
	if s.getUserByEmailFn != nil {
		return s.getUserByEmailFn(ctx, email)
	}
	user, ok := s.usersByEmail[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return IdentityUser{}, ErrIdentityNotFound
	}
	return user, nil
}

func (s *seedFakeIdentity) UpdateEmailVerification(_ context.Context, userID string, verified bool) error {
	user, ok := s.usersByID[userID]
	if !ok {
		return ErrIdentityNotFound
	}
	user.EmailVerified = verified
	s.putUser(user)
	return nil
}

func (s *seedFakeIdentity) AddOrganizationUserByIDAsAdmin(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (IdentityMembership, error) {
	if s.addMemberFn != nil {
		return s.addMemberFn(ctx, orgSlug, userID, roleSlugs, isOrgAdmin)
	}
	if _, ok := s.orgs[orgSlug]; !ok {
		return IdentityMembership{}, ErrIdentityNotFound
	}
	user, ok := s.usersByID[userID]
	if !ok {
		return IdentityMembership{}, ErrIdentityNotFound
	}
	m := IdentityMembership{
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

func (s *seedFakeIdentity) ListOrganizationMemberships(ctx context.Context, orgSlug string) ([]IdentityMembership, error) {
	if s.listMembershipsFn != nil {
		return s.listMembershipsFn(ctx, orgSlug)
	}
	return append([]IdentityMembership(nil), s.memberships[orgSlug]...), nil
}

func (s *seedFakeIdentity) UpdateUserLabels(_ context.Context, userID string, labels []string) (IdentityUser, error) {
	user, ok := s.usersByID[userID]
	if !ok {
		return IdentityUser{}, ErrIdentityNotFound
	}
	user.Labels = append([]string(nil), labels...)
	user.IsOrgAdmin = hasIdentityLabel(labels, identityOrgAdminLabel)
	s.putUser(user)
	return user, nil
}

func (s *seedFakeIdentity) putUser(user IdentityUser) {
	s.usersByID[user.ID] = user
	s.usersByEmail[strings.ToLower(strings.TrimSpace(user.Email))] = user
}

func writeSeedTestConfigDir(t *testing.T) string {
	t.Helper()
	return writeSeedTestConfigDirWithLeaves(t, 1)
}

func writeSeedTestConfigDirWithLeaves(t *testing.T, leafCount int) string {
	t.Helper()
	if leafCount < 1 {
		t.Fatalf("leafCount = %d, want >= 1", leafCount)
	}
	dir := t.TempDir()
	var taxonomy strings.Builder
	taxonomy.WriteString("categories:\n  - slug: supply-chain\n    name: Supply Chain\n    icon: batch-traceability\n    sortOrder: 1\n    subCategories:\n")
	for i := 0; i < leafCount; i++ {
		slug := "leaf-" + string(rune('a'+i))
		name := "Leaf " + string(rune('A'+i))
		if leafCount == 1 {
			slug = "procurement"
			name = "Procurement"
		}
		taxonomy.WriteString("      - slug: " + slug + "\n")
		taxonomy.WriteString("        name: " + name + "\n")
		taxonomy.WriteString("        icon: procurement-workflow\n")
		taxonomy.WriteString("        sortOrder: " + strconv.Itoa(i+1) + "\n")
	}
	if err := os.WriteFile(filepath.Join(dir, "categories.yaml"), []byte(taxonomy.String()), 0o644); err != nil {
		t.Fatalf("write categories: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "demo.yaml"), []byte(minimalCategorizedWorkflowYAML(
		"  categorySlug: supply-chain\n  subCategorySlug: procurement\n",
	)), 0o644); err != nil {
		t.Fatalf("write workflow: %v", err)
	}
	return dir
}

type fixedCatalogRNG struct{ n int }

func (r *fixedCatalogRNG) Intn(n int) int {
	if n <= 0 {
		return 0
	}
	if r.n < 0 {
		return 0
	}
	if r.n >= n {
		return n - 1
	}
	return r.n
}

package main

import (
	"os"
	"slices"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func testChainSet(t *testing.T) org.ConfigSet {
	t.Helper()
	set, err := org.LoadOrgConfigSet(os.DirFS("../../internal/org/testdata/chains"))
	if err != nil {
		t.Fatal(err)
	}
	set.Orgs = []org.SeedOrg{{Slug: "lab-a", Name: "Lab A"}, {Slug: "lab-b", Name: "Lab B"}}
	if err := org.ValidateChainSet(set); err != nil {
		t.Fatal(err)
	}
	return set
}

func TestEmbeddedOrgsCanonifyToTheirSlug(t *testing.T) {
	set, err := org.EmbeddedConfigSet()
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range set.Orgs {
		if got := demoOrgSlug(o.Name); got != o.Slug {
			t.Errorf("orgs.yaml %q: slug.From(%q) = %q, want the slug", o.Slug, o.Name, got)
		}
	}
}

func TestDemoFixtureWithConfigSetDerivesOrgsRolesAndUsers(t *testing.T) {
	set := testChainSet(t)
	// Lab A also names a role only in a Task: the org's role list is the union.
	set.Configs[0].Roles = append(set.Configs[0].Roles, "reviewer")

	fixture := demoFixtureWithConfigSet(defaultDemoFixture(), set)

	for _, slug := range []string{"lab-a", "lab-b"} {
		i := slices.IndexFunc(fixture.Orgs, func(o demoFixtureOrg) bool { return demoOrgSlug(o.Name) == slug })
		if i < 0 {
			t.Fatalf("org %s missing from the identity fixture", slug)
		}
		i = slices.IndexFunc(fixture.Users, func(u demoFixtureUser) bool { return u.Email == slug+"@demo.attesta.test" })
		if i < 0 {
			t.Fatalf("demo user for %s missing", slug)
		}
		u := fixture.Users[i]
		if u.Password != u.Email || !slices.Equal(u.OrgAdminSlugs, []string{slug}) {
			t.Errorf("%s: password/admin = %q/%v", slug, u.Password, u.OrgAdminSlugs)
		}
	}
	labA := fixture.Orgs[slices.IndexFunc(fixture.Orgs, func(o demoFixtureOrg) bool { return o.Name == "Lab A" })]
	var slugs []string
	for _, r := range labA.Roles {
		slugs = append(slugs, r.Slug)
	}
	if !slices.Equal(slugs, []string{"operator", "reviewer"}) {
		t.Fatalf("Lab A roles = %v", slugs)
	}
	userA := fixture.Users[slices.IndexFunc(fixture.Users, func(u demoFixtureUser) bool { return u.Email == "lab-a@demo.attesta.test" })]
	if !slices.Equal(userA.MembershipRoles["lab-a"], slugs) {
		t.Fatalf("lab-a member roles = %v, want the org roles %v", userA.MembershipRoles["lab-a"], slugs)
	}
	admin := fixture.Users[slices.IndexFunc(fixture.Users, func(u demoFixtureUser) bool { return u.PlatformAdmin })]
	if !slices.Contains(admin.OrgAdminSlugs, "lab-a") || !slices.Contains(admin.OrgAdminSlugs, "lab-b") {
		t.Fatalf("platform admin orgs = %v", admin.OrgAdminSlugs)
	}
}

func TestSeedCreatesIdentityAndConfigsForEverySetOrg(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@attesta.com")
	t.Setenv("ADMIN_PASSWORD", "admin@attesta.com")
	set := testChainSet(t)
	identity := newSeedFakeIdentity()
	configs := org.NewMemoryConfigStore()

	if err := seedFixtures(t.Context(), SeedDeps{
		Identity:   identity,
		Store:      taxonomy.NewMemoryStore(),
		ConfigDir:  writeSeedTestConfigDir(t),
		OrgConfigs: configs,
		OrgDomains: org.NewMemoryDomainStore(),
		OrgDPPs:    org.NewMemoryDPPStore(), OrgFiles: org.NewMemoryFileStore(),
		ConfigSet: &set,
	}); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []org.Scope{{Org: "lab-a", Stream: "chain-collect"}, {Org: "lab-b", Stream: "chain-analyse"}} {
		if _, err := configs.ActiveVersion(t.Context(), scope); err != nil {
			t.Errorf("%v: %v", scope, err)
		}
		if _, err := identity.GetOrganizationBySlug(t.Context(), scope.Org); err != nil {
			t.Errorf("identity org %s: %v", scope.Org, err)
		}
		if _, err := identity.GetUserByEmail(t.Context(), scope.Org+"@demo.attesta.test"); err != nil {
			t.Errorf("demo user for %s: %v", scope.Org, err)
		}
	}
}

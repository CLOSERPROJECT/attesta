package main

import (
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/slug"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
)

type demoFixtureOrg struct {
	Name  string
	Roles []identity.Role
}

type demoFixtureUser struct {
	Email           string
	Password        string
	Name            string
	PlatformAdmin   bool
	OrgAdminSlugs   []string
	MembershipRoles map[string][]string
}

type demoFixture struct {
	Orgs  []demoFixtureOrg
	Users []demoFixtureUser
}

// Feragame demo org / operators (Cerbos Commit demos on /app).
const (
	demoFeragameOrgSlug         = "feragame"
	demoOrgAdminUserEmail       = "admin@feragame.com"
	demoAdministrationUserEmail = "administration@feragame.com"
	demoLogisticUserEmail       = "logistic@feragame.com"
	demoLineUserEmail           = "line@feragame.com"
)

func feragameOrgDef() demoFixtureOrg {
	cfg, err := org.LoadFeragameConfigFixture()
	if err != nil {
		panic("feragame org roles: " + err.Error())
	}
	roles := identityRolesFromDefs(cfg.RoleDefs)
	if len(roles) == 0 {
		panic("feragame org roles: fixture roles block empty")
	}
	return demoFixtureOrg{Name: "Feragame", Roles: roles}
}

func identityRolesFromDefs(defs []org.RoleDef) []identity.Role {
	out := make([]identity.Role, 0, len(defs))
	for _, def := range defs {
		slug := strings.TrimSpace(def.Slug)
		if slug == "" {
			continue
		}
		name := strings.TrimSpace(def.Name)
		if name == "" {
			name = slug
		}
		out = append(out, identity.Role{
			Slug:    slug,
			Name:    name,
			Palette: strings.TrimSpace(def.Palette),
		})
	}
	return out
}

func feragameLivingUsers() []demoFixtureUser {
	return []demoFixtureUser{
		{
			Email:         demoOrgAdminUserEmail,
			Password:      demoOrgAdminUserEmail,
			Name:          "Living All Roles",
			OrgAdminSlugs: []string{demoFeragameOrgSlug},
			MembershipRoles: map[string][]string{
				demoFeragameOrgSlug: {"administration", "logistic", "line"},
			},
		},
		{
			Email:    demoAdministrationUserEmail,
			Password: demoAdministrationUserEmail,
			Name:     "Living Administration",
			MembershipRoles: map[string][]string{
				demoFeragameOrgSlug: {"administration"},
			},
		},
		{
			Email:    demoLogisticUserEmail,
			Password: demoLogisticUserEmail,
			Name:     "Living Logistic",
			MembershipRoles: map[string][]string{
				demoFeragameOrgSlug: {"logistic"},
			},
		},
		{
			Email:    demoLineUserEmail,
			Password: demoLineUserEmail,
			Name:     "Living Line",
			MembershipRoles: map[string][]string{
				demoFeragameOrgSlug: {"line"},
			},
		},
	}
}

// Scoped so Feragame hard-reset never touches orgs 1–3, the marker org among them.
func feragameDemoFixture() demoFixture {
	users := []demoFixtureUser{{
		Email:         "admin@attesta.com",
		Password:      "admin@attesta.com",
		Name:          "Platform Admin",
		PlatformAdmin: true,
		OrgAdminSlugs: []string{demoFeragameOrgSlug},
	}}
	users = append(users, feragameLivingUsers()...)
	return demoFixture{
		Orgs:  []demoFixtureOrg{feragameOrgDef()},
		Users: users,
	}
}

func defaultDemoFixture() demoFixture {
	users := []demoFixtureUser{
		{
			Email:         "admin@attesta.com",
			Password:      "admin@attesta.com",
			Name:          "Platform Admin",
			PlatformAdmin: true,
			OrgAdminSlugs: []string{"organization-1", "organization-2", "organization-3", demoFeragameOrgSlug},
		},
		{
			Email:         "admin@org1.com",
			Password:      "admin@org1.com",
			Name:          "Org 1 Admin",
			OrgAdminSlugs: []string{"organization-1"},
			MembershipRoles: map[string][]string{
				"organization-1": {"chemist", "mechanic", "supervisor"},
			},
		},
		{
			Email:         "admin@org2.com",
			Password:      "admin@org2.com",
			Name:          "Org 2 Admin",
			OrgAdminSlugs: []string{"organization-2"},
			MembershipRoles: map[string][]string{
				"organization-2": {"analyst"},
			},
		},
		{
			Email:         "admin@org3.com",
			Password:      "admin@org3.com",
			Name:          "Org 3 Admin",
			OrgAdminSlugs: []string{"organization-3"},
			MembershipRoles: map[string][]string{
				"organization-3": {"qainspector"},
			},
		},
	}
	users = append(users, feragameLivingUsers()...)
	return demoFixture{
		Orgs: []demoFixtureOrg{
			{
				Name: "Organization 1",
				Roles: []identity.Role{
					{Slug: "chemist", Name: "Chemist", Palette: "blue"},
					{Slug: "mechanic", Name: "Mechanic", Palette: "blue"},
					{Slug: "supervisor", Name: "Supervisor", Palette: "cyan"},
				},
			},
			{
				Name: "Organization 2",
				Roles: []identity.Role{
					{Slug: "analyst", Name: "Analyst", Palette: "emerald"},
				},
			},
			{
				Name: "Organization 3",
				Roles: []identity.Role{
					{Slug: "qainspector", Name: "QA Inspector", Palette: "pink"},
				},
			},
			feragameOrgDef(),
		},
		Users: users,
	}
}

func demoFixtureWithPlatformAdminFromEnv(base demoFixture) demoFixture {
	email, password, ok := identity.PlatformAdmin()
	if !ok {
		return base
	}
	out := base
	out.Users = append([]demoFixtureUser(nil), base.Users...)
	for i := range out.Users {
		if !out.Users[i].PlatformAdmin {
			continue
		}
		out.Users[i].Email = email
		out.Users[i].Password = password
		return out
	}
	return out
}

func demoOrgSlug(name string) string {
	return slug.From(strings.TrimSpace(name))
}

const demoSetUserDomain = "demo.attesta.test"

// demoFixtureOrgsFromSet is one org and one org-admin demo user per orgs.yaml
// entry. The user holds every role the org's Configs name, so Cerbos membership
// matches what each Task requires.
func demoFixtureOrgsFromSet(set org.ConfigSet) ([]demoFixtureOrg, []demoFixtureUser) {
	var orgs []demoFixtureOrg
	var users []demoFixtureUser
	for _, o := range set.Orgs {
		roles := identityRolesFromDefs(set.OrgRoles(o.Slug))
		orgs = append(orgs, demoFixtureOrg{Name: o.Name, Roles: roles})
		slugs := make([]string, 0, len(roles))
		for _, r := range roles {
			slugs = append(slugs, r.Slug)
		}
		email := o.Slug + "@" + demoSetUserDomain
		users = append(users, demoFixtureUser{
			Email:           email,
			Password:        email,
			Name:            o.Name + " Demo",
			OrgAdminSlugs:   []string{o.Slug},
			MembershipRoles: map[string][]string{o.Slug: slugs},
		})
	}
	return orgs, users
}

// demoFixtureWithConfigSet adds the set's orgs and demo users to base and makes
// Platform Admin an admin of each. An org base already has keeps its entry and
// gains the set's roles.
func demoFixtureWithConfigSet(base demoFixture, set org.ConfigSet) demoFixture {
	setOrgs, setUsers := demoFixtureOrgsFromSet(set)
	out := demoFixture{
		Orgs:  append([]demoFixtureOrg(nil), base.Orgs...),
		Users: append([]demoFixtureUser(nil), base.Users...),
	}
	for _, so := range setOrgs {
		i := slices.IndexFunc(out.Orgs, func(o demoFixtureOrg) bool { return demoOrgSlug(o.Name) == demoOrgSlug(so.Name) })
		if i < 0 {
			out.Orgs = append(out.Orgs, so)
			continue
		}
		merged := append([]identity.Role(nil), out.Orgs[i].Roles...)
		for _, r := range so.Roles {
			if !slices.ContainsFunc(merged, func(m identity.Role) bool { return m.Slug == r.Slug }) {
				merged = append(merged, r)
			}
		}
		out.Orgs[i].Roles = merged
	}
	out.Users = append(out.Users, setUsers...)
	for i := range out.Users {
		if out.Users[i].PlatformAdmin {
			for _, so := range setOrgs {
				out.Users[i].OrgAdminSlugs = append(slices.Clone(out.Users[i].OrgAdminSlugs), demoOrgSlug(so.Name))
			}
		}
	}
	return out
}

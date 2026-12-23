package main

import (
	"context"
	"html"
	"net/http"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/router"
)

// organizationTestArea is the Organization console behind the real guards. A test sets what
// it needs.
type organizationTestArea struct {
	identity   identity.Store
	authorizer access.Authorizer
	site       *page.Site
	now        func() time.Time
	requests   affiliation.Store
}

func (a *organizationTestArea) nowUTC() time.Time {
	if a.now == nil {
		return time.Now().UTC()
	}
	return a.now().UTC()
}

func (a *organizationTestArea) members() *affiliation.Affiliation {
	if a.requests == nil {
		a.requests = affiliation.NewMemoryStore()
	}
	return affiliation.New(a.identity, a.requests, &mail.Recorder{}, a.nowUTC, nil)
}

func (a *organizationTestArea) guards() access.Guards {
	return access.New(a.identity, a.members(), a.authorizer, a.nowUTC)
}

func (a *organizationTestArea) pages() organizationPages {
	return newOrganizationPages(a.site, a.identity, a.members(), a.guards(), a.nowUTC)
}

// ServeHTTP repeats the Organization rows of cmd/server, which judges them in its route tests.
func (a *organizationTestArea) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	is, on := a.guards(), a.pages()
	if a.site != nil {
		a.site.Greet(plainMembers{}, plainMembers{})
	}
	nothingForYou := func(w http.ResponseWriter, r *http.Request, _ access.Verified) { http.NotFound(w, r) }
	nothingToRun := func(w http.ResponseWriter, r *http.Request, _ access.PlatformAdmin) { http.NotFound(w, r) }
	rows := router.WithSlash(
		is.Verified("GET /my/organization", on.Landing),
		router.MethodFirst(is.OrgAdmin("GET /my/organization/profile", on.Console)),
		router.MethodFirst(is.OrgAdmin("GET /my/organization/members", on.Console)),
		is.OrgAdmin("GET /my/organization/roles", on.Console),
		is.OrgAdmin("POST /my/organization/roles", on.ChangeRoles),
		is.OrgAdmin("GET /my/organization/users", on.ToProfile),
		is.OrgAdmin("POST /my/organization/users", on.ChangeMembers),
	)
	rows = append(rows,
		is.Anyone("GET /organization/logo/{slug...}", on.PublicLogo),
		is.OrgAdmin("GET /my/organization/logo/{file...}", on.Logo),
		is.Verified("/my/organization/logo", nothingForYou),
		is.Verified("/my/organization/logo/{$}", nothingForYou),
		is.Verified("/my/", nothingForYou),
		is.PlatformAdmin("GET /admin/organizations/logo/{file...}", on.AnyLogo),
		is.PlatformAdmin("/admin/organizations/", nothingToRun),
		is.PlatformAdmin("/admin/organizations/logo", nothingToRun),
	)
	router.New(rows...).ServeHTTP(w, r)
}

// plainMembers draws the account menu and marks nothing: whose links and marks the menu
// has is not for the console to say.
type plainMembers struct{}

func (plainMembers) AccountMenu(identity.User) page.AccountMenu {
	return page.AccountMenu{ShowLogout: true}
}

func (plainMembers) Attention(context.Context, identity.User) (page.Attention, error) {
	return page.Attention{}, nil
}

func (plainMembers) HasWork(context.Context, identity.User) (bool, error) { return false, nil }

// consoleTemplates stands in for the page templates where a test reads only what the
// console puts on them.
func consoleTemplates() string {
	return `
{{define "layout.html"}}{{if eq .Body "org_admin_body"}}{{template "org_admin_body" .}}{{end}}{{end}}
{{define "org_admin_body"}}ORG_ADMIN {{.Organization.Slug}} ROLES {{len .Roles}} INVITES {{len .Invites}} USERS {{len .Users}} {{range .Users}}{{range .RoleOptions}}{{if .Selected}}ROLE_STYLE {{.Palette}} {{end}}{{end}}{{end}} {{if .Error}} {{.Error}}{{end}}{{end}}
{{define "org_admin_main"}}ORG_ADMIN_MAIN {{.ActivePanel}}{{end}}
{{define "org_admin.html"}}{{template "layout.html" .}}{{end}}
`
}

func consoleVisitor(t testing.TB) pagetest.Visitor {
	t.Helper()
	return pagetest.Visitor{Site: pagetest.Site(t, organizationTemplateFuncs()), Language: "en"}
}

func consoleText(t testing.TB, key string) string {
	t.Helper()
	return consoleVisitor(t).T(key)
}

func consoleTextInHTML(t testing.TB, key string) string {
	t.Helper()
	return html.EscapeString(consoleText(t, key))
}

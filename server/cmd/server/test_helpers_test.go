package main

import (
	"net/http"
	"net/http/httptest"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

func testTemplates() string {
	return `
	{{define "layout.html"}}
	  NAV Home Backoffice{{if .ShowAdminLink}} Admin{{end}}{{if .ShowMyOrgLink}} MyOrg{{end}}{{if .ShowAccountSettings}} AccountSettings{{end}} |
	  {{if eq .Body "home_picker_body"}}{{template "home_picker_body" .}}
	  {{else if eq .Body "public_home_body"}}{{template "public_home_body" .}}
	  {{else if eq .Body "signup_body"}}{{template "signup_body" .}}
	  {{else if eq .Body "platform_admin_body"}}{{template "platform_admin_body" .}}
	  {{else if eq .Body "org_admin_body"}}{{template "org_admin_body" .}}
  {{else if eq .Body "org_dpp_body"}}{{template "org_dpp_body" .}}
  {{else if eq .Body "about_body"}}{{template "about_body" .}}{{end}}
{{end}}
	{{define "home_picker_body"}}HOME_PICKER{{end}}
	{{define "public_home_body"}}PUBLIC_HOME{{end}}
	{{define "public_home.html"}}{{template "layout.html" .}}{{end}}
	{{define "signup_body"}}SIGNUP {{.Email}} {{.ErrorKey}}{{end}}
	{{define "signup.html"}}{{template "layout.html" .}}{{end}}
	{{define "platform_admin_body"}}PLATFORM_ADMIN {{.ActivePanel}} {{len .Organizations}} {{.Confirmation}}{{if .Error}} {{.Error}}{{end}}{{end}}
	{{define "admin_console"}}ADMIN_CONSOLE {{.Title}} {{.Subtitle}}{{end}}
	{{define "platform_admin_results"}}PLATFORM_ADMIN_RESULTS ORGS {{len .Organizations}} {{.Confirmation}}{{if .Error}} {{.Error}}{{end}}{{end}}
	{{define "platform_admin.html"}}{{template "layout.html" .}}{{end}}
	{{define "home.html"}}{{template "layout.html" .}}{{end}}
{{define "org_admin_body"}}ORG_ADMIN {{.Organization.Slug}} ROLES {{len .Roles}} INVITES {{len .Invites}} USERS {{len .Users}} {{range .Users}}{{range .RoleOptions}}{{if .Selected}}ROLE_STYLE {{.Palette}} {{end}}{{end}}{{end}} {{if .Error}} {{.Error}}{{end}}{{end}}
{{define "org_admin_main"}}ORG_ADMIN_MAIN {{.ActivePanel}}{{end}}
{{define "org_admin.html"}}{{template "layout.html" .}}{{end}}
{{define "org_dpp_body"}}ORG_DPP GTIN {{.GTIN}} LOT {{.Lot}} SERIAL {{.Serial}} LINK {{.DigitalLink}} NAME {{.ProductName}} SNAPSHOT {{.SnapshotJSON}}{{end}}
{{define "org_dpp.html"}}{{template "layout.html" .}}{{end}}
{{define "about_body"}}ABOUT{{end}}
{{define "about.html"}}{{template "layout.html" .}}{{end}}
`
}

// testMux gives the server an empty affiliation when the test did not bring its own.
func testMux(server *Server) http.Handler {
	if server.affiliation == nil {
		server.affiliation = testAffiliation(server, affiliation.NewMemoryStore())
	}
	if server.site != nil {
		server.site.Greet(server.greeting())
	}
	return server.newMux()
}

// pageFor is what every page says to user. The server gets a site when the test did not
// bring its own.
func pageFor(server *Server, user *access.User) page.Base {
	if server.site == nil {
		server.site = pagetest.SiteOf("")
	}
	testMux(server)
	return server.site.BaseFor(httptest.NewRequest(http.MethodGet, "/", nil), user.Person(), "any_body")
}

func testAffiliation(server *Server, store affiliation.Store) *affiliation.Affiliation {
	return affiliation.New(server.identity, store, &mail.Recorder{}, server.now, platformAdminEmails())
}

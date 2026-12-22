package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
	"go.mongodb.org/mongo-driver/bson/primitive"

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
{{define "org_admin_body"}}ORG_ADMIN {{.Organization.Slug}} ROLES {{len .Roles}} INVITES {{len .Invites}} USERS {{len .Users}} {{range .Users}}{{range .RoleOptions}}{{if .Selected}}ROLE_STYLE {{.Palette}} {{end}}{{end}}{{end}} {{.InviteLink}}{{if .Error}} {{.Error}}{{end}}{{end}}
{{define "org_admin_main"}}ORG_ADMIN_MAIN {{.ActivePanel}}{{end}}
{{define "org_admin.html"}}{{template "layout.html" .}}{{end}}
{{define "org_dpp_body"}}ORG_DPP GTIN {{.GTIN}} LOT {{.Lot}} SERIAL {{.Serial}} LINK {{.DigitalLink}} NAME {{.ProductName}} SNAPSHOT {{.SnapshotJSON}}{{end}}
{{define "org_dpp.html"}}{{template "layout.html" .}}{{end}}
{{define "about_body"}}ABOUT{{end}}
{{define "about.html"}}{{template "layout.html" .}}{{end}}
`
}

func identityUserFromAccountUser(user access.User) identity.User {
	orgSlug := strings.TrimSpace(user.OrgSlug)
	identityUserID := firstNonEmpty(strings.TrimSpace(user.IdentityUserID), strings.TrimSpace(user.Email))
	roleSlugs := make([]string, 0, len(user.RoleSlugs))
	isOrgAdmin := false
	for _, roleSlug := range slug.Unique(user.RoleSlugs) {
		if containsRole([]string{roleSlug}, "org-admin") || containsRole([]string{roleSlug}, "org_admin") {
			isOrgAdmin = true
			continue
		}
		roleSlugs = append(roleSlugs, roleSlug)
	}
	return identity.User{
		ID:            identityUserID,
		Email:         strings.TrimSpace(user.Email),
		OrgSlug:       orgSlug,
		RoleSlugs:     roleSlugs,
		IsOrgAdmin:    isOrgAdmin,
		Status:        strings.TrimSpace(user.Status),
		EmailVerified: user.EmailVerified,
	}
}

func testIdentityForSessions(now time.Time, sessions map[string]access.User) *identitytest.Store {
	return &identitytest.Store{
		// Default respectEmailVerified=false force-verifies GetCurrentUser so app-flow
		// fixtures need not set AccountUser.EmailVerified. Tests that need unverified
		// sessions use testIdentityForSessionsRespectingEmailVerified.
		GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
			user, ok := sessions[strings.TrimSpace(sessionSecret)]
			if !ok {
				return identity.Session{}, identity.ErrUnauthorized
			}
			return identitytest.Session(sessionSecret, firstNonEmpty(strings.TrimSpace(user.IdentityUserID), strings.TrimSpace(user.Email)), now.Add(24*time.Hour)), nil
		},
		GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
			user, ok := sessions[strings.TrimSpace(sessionSecret)]
			if !ok {
				return identity.User{}, identity.ErrUnauthorized
			}
			return identityUserFromAccountUser(user), nil
		},
	}
}

// testIdentityForSessionsRespectingEmailVerified honors AccountUser.EmailVerified
// (including false) instead of force-verifying GetCurrentUser.
func testIdentityForSessionsRespectingEmailVerified(now time.Time, sessions map[string]access.User) *identitytest.Store {
	identity := testIdentityForSessions(now, sessions)
	identity.RespectEmailVerified = true
	return identity
}

// identityWithoutSecrets signs user in with any cookie, and leaves the secret out of the session.
func identityWithoutSecrets(now time.Time, user identity.User) *identitytest.Store {
	return &identitytest.Store{
		RespectEmailVerified: true,
		GetSessionFunc: func(context.Context, string) (identity.Session, error) {
			return identitytest.Session("", user.ID, now.Add(time.Hour)), nil
		},
		GetCurrentUserFunc: func(context.Context, string) (identity.User, error) { return user, nil },
	}
}

type fakeAuthorizer struct {
	accessDecide func(user *access.User, resourceKind, resourceID string, resourceAttr map[string]interface{}, action string) (bool, error)
}

func (f fakeAuthorizer) CanAccess(ctx context.Context, user *access.User, resourceKind, resourceID string, resourceAttr map[string]interface{}, action string) (bool, error) {
	if f.accessDecide == nil {
		return fakeCanAccessDecision(user, resourceKind, resourceAttr, action), nil
	}
	return f.accessDecide(user, resourceKind, resourceID, resourceAttr, action)
}

func fakeCanAccessDecision(user *access.User, resourceKind string, resourceAttr map[string]interface{}, action string) bool {
	if user == nil {
		return false
	}
	switch {
	case resourceKind == access.CerbosResourcePlatformAdminConsole && action == access.CerbosActionAccess:
		return user.IsPlatformAdmin
	case resourceKind == access.CerbosResourceOrgAdminConsole && action == access.CerbosActionAccess:
		return access.UserIsOrgAdmin(user)
	default:
		return false
	}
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

// failingAffiliationStore fails the calls whose error is set.
type failingAffiliationStore struct {
	affiliation.Store
	listErr           error
	findJoinErr       error
	findCreationErr   error
	deleteJoinErr     error
	deleteCreationErr error
}

func (s failingAffiliationStore) ListPendingJoinRequestsByOrg(ctx context.Context, orgSlug string) ([]affiliation.JoinRequest, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	return s.Store.ListPendingJoinRequestsByOrg(ctx, orgSlug)
}

func (s failingAffiliationStore) ListPendingOrganizationCreationRequests(ctx context.Context) ([]affiliation.OrganizationCreationRequest, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	return s.Store.ListPendingOrganizationCreationRequests(ctx)
}

func (s failingAffiliationStore) FindPendingJoinRequestByUser(ctx context.Context, userID string) (*affiliation.JoinRequest, error) {
	if s.findJoinErr != nil {
		return nil, s.findJoinErr
	}
	return s.Store.FindPendingJoinRequestByUser(ctx, userID)
}

func (s failingAffiliationStore) FindPendingOrganizationCreationRequestByUser(ctx context.Context, userID string) (*affiliation.OrganizationCreationRequest, error) {
	if s.findCreationErr != nil {
		return nil, s.findCreationErr
	}
	return s.Store.FindPendingOrganizationCreationRequestByUser(ctx, userID)
}

func (s failingAffiliationStore) DeleteJoinRequest(ctx context.Context, id primitive.ObjectID) error {
	if s.deleteJoinErr != nil {
		return s.deleteJoinErr
	}
	return s.Store.DeleteJoinRequest(ctx, id)
}

func (s failingAffiliationStore) DeleteOrganizationCreationRequest(ctx context.Context, id primitive.ObjectID) error {
	if s.deleteCreationErr != nil {
		return s.deleteCreationErr
	}
	return s.Store.DeleteOrganizationCreationRequest(ctx, id)
}

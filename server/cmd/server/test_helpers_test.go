package main

import (
	"context"
	"html/template"
	"strings"
	"time"
)

func testTemplates() *template.Template {
	return template.Must(template.New("test").Parse(`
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
	{{define "home_picker_body"}}HOME_PICKER GROUPS {{len .Groups}}{{end}}
	{{define "public_home_body"}}PUBLIC_HOME{{end}}
	{{define "public_home.html"}}{{template "layout.html" .}}{{end}}
	{{define "signup_body"}}SIGNUP {{.Email}} {{.ErrorKey}}{{end}}
	{{define "signup.html"}}{{template "layout.html" .}}{{end}}
	{{define "platform_admin_body"}}PLATFORM_ADMIN {{.ActivePanel}} {{len .Organizations}} {{.Confirmation}}{{range .Categories}} CAT {{.Name}} {{.IconURL}}{{range .SubCategories}} SUB {{.Name}} {{.IconURL}}{{end}}{{end}}{{if .Error}} {{.Error}}{{end}}{{end}}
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
`))
}

func identityUserFromAccountUser(user AccountUser) IdentityUser {
	orgSlug := strings.TrimSpace(user.OrgSlug)
	identityUserID := firstNonEmpty(strings.TrimSpace(user.IdentityUserID), strings.TrimSpace(user.Email))
	labels := make([]string, 0, len(user.RoleSlugs))
	isOrgAdmin := false
	for _, roleSlug := range canonifyRoleSlugs(user.RoleSlugs) {
		if containsRole([]string{roleSlug}, "org-admin") || containsRole([]string{roleSlug}, "org_admin") {
			isOrgAdmin = true
			continue
		}
		labels = append(labels, encodeIdentityRoleLabel(roleSlug))
	}
	if isOrgAdmin {
		labels = append(labels, identityOrgAdminLabel)
	}
	return IdentityUser{
		ID:            identityUserID,
		Email:         strings.TrimSpace(user.Email),
		OrgSlug:       orgSlug,
		Labels:        labels,
		IsOrgAdmin:    isOrgAdmin,
		Status:        strings.TrimSpace(user.Status),
		EmailVerified: user.EmailVerified,
	}
}

func testIdentityForSessions(now time.Time, sessions map[string]AccountUser) *fakeIdentityStore {
	return &fakeIdentityStore{
		// Default respectEmailVerified=false force-verifies GetCurrentUser so app-flow
		// fixtures need not set AccountUser.EmailVerified. Tests that need unverified
		// sessions use testIdentityForSessionsRespectingEmailVerified.
		getSessionFunc: func(ctx context.Context, sessionSecret string) (IdentitySession, error) {
			user, ok := sessions[strings.TrimSpace(sessionSecret)]
			if !ok {
				return IdentitySession{}, ErrIdentityUnauthorized
			}
			return fakeIdentitySession(sessionSecret, firstNonEmpty(strings.TrimSpace(user.IdentityUserID), strings.TrimSpace(user.Email), user.ID.Hex()), now.Add(24*time.Hour)), nil
		},
		getCurrentUserFunc: func(ctx context.Context, sessionSecret string) (IdentityUser, error) {
			user, ok := sessions[strings.TrimSpace(sessionSecret)]
			if !ok {
				return IdentityUser{}, ErrIdentityUnauthorized
			}
			return identityUserFromAccountUser(user), nil
		},
	}
}

// testIdentityForSessionsRespectingEmailVerified honors AccountUser.EmailVerified
// (including false) instead of force-verifying GetCurrentUser.
func testIdentityForSessionsRespectingEmailVerified(now time.Time, sessions map[string]AccountUser) *fakeIdentityStore {
	identity := testIdentityForSessions(now, sessions)
	identity.respectEmailVerified = true
	return identity
}

type fakeAuthorizer struct {
	decide       func(actor Actor, processID string, workflowKey string, sub WorkflowSub, stepOrder int, stepOrgSlug string, sequenceOK bool) (bool, error)
	accessDecide func(user *AccountUser, resourceKind, resourceID string, resourceAttr map[string]interface{}, action string) (bool, error)
}

func (f fakeAuthorizer) CanComplete(ctx context.Context, actor Actor, processID string, workflowKey string, sub WorkflowSub, stepOrder int, stepOrgSlug string, sequenceOK bool) (bool, error) {
	if f.decide == nil {
		return true, nil
	}
	return f.decide(actor, processID, workflowKey, sub, stepOrder, stepOrgSlug, sequenceOK)
}

func (f fakeAuthorizer) CanAccess(ctx context.Context, user *AccountUser, resourceKind, resourceID string, resourceAttr map[string]interface{}, action string) (bool, error) {
	if f.accessDecide == nil {
		return fakeCanAccessDecision(user, resourceKind, resourceAttr, action), nil
	}
	return f.accessDecide(user, resourceKind, resourceID, resourceAttr, action)
}

func fakeCanAccessDecision(user *AccountUser, resourceKind string, resourceAttr map[string]interface{}, action string) bool {
	if user == nil {
		return false
	}
	switch {
	case resourceKind == cerbosResourcePlatformAdminConsole && action == cerbosActionAccess:
		return user.IsPlatformAdmin
	case resourceKind == cerbosResourceOrgAdminConsole && action == cerbosActionAccess:
		return userIsOrgAdmin(user)
	default:
		return false
	}
}

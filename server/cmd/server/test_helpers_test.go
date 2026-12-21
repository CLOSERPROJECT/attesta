package main

import (
	"context"
	"fmt"
	"html/template"
	"os"
	"strings"
	"time"
)

func testRuntimeConfig() RuntimeConfig {
	schema := map[string]interface{}{"type": "object"}
	return RuntimeConfig{
		Workflow: WorkflowDef{
			Name: "Demo workflow",
			Steps: []WorkflowStep{
				{
					StepID: "1",
					Title:  "Step 1",
					Order:  1,
					Substep: []WorkflowSub{
						{SubstepID: "1.1", Title: "A", Order: 1, Role: "dep1", InputKey: "value", InputType: "formata", Schema: schema},
						{SubstepID: "1.2", Title: "B", Order: 2, Role: "dep1", InputKey: "note", InputType: "formata", Schema: schema},
						{SubstepID: "1.3", Title: "C", Order: 3, Role: "dep1", InputKey: "attachment", InputType: "formata", Schema: schema},
					},
				},
				{
					StepID: "2",
					Title:  "Step 2",
					Order:  2,
					Substep: []WorkflowSub{
						{SubstepID: "2.1", Title: "D", Order: 1, Role: "dep2", InputKey: "value", InputType: "formata", Schema: schema},
						{SubstepID: "2.2", Title: "E", Order: 2, Role: "dep2", InputKey: "note", InputType: "formata", Schema: schema},
					},
				},
				{
					StepID: "3",
					Title:  "Step 3",
					Order:  3,
					Substep: []WorkflowSub{
						{SubstepID: "3.1", Title: "F", Order: 1, Role: "dep3", InputKey: "value", InputType: "formata", Schema: schema},
						{SubstepID: "3.2", Title: "G", Order: 2, Role: "dep3", InputKey: "note", InputType: "formata", Schema: schema},
					},
				},
			},
		},
		Departments: []Department{
			{ID: "dep1", Name: "Department 1"},
			{ID: "dep2", Name: "Department 2"},
			{ID: "dep3", Name: "Department 3"},
		},
		Users: []User{
			{ID: "u1", Name: "User 1", DepartmentID: "dep1"},
			{ID: "u2", Name: "User 2", DepartmentID: "dep2"},
			{ID: "u3", Name: "User 3", DepartmentID: "dep3"},
		},
	}
}

func testFormataRuntimeConfig() RuntimeConfig {
	cfg := testRuntimeConfig()
	for stepIndex := range cfg.Workflow.Steps {
		for substepIndex := range cfg.Workflow.Steps[stepIndex].Substep {
			substep := &cfg.Workflow.Steps[stepIndex].Substep[substepIndex]
			substep.InputType = "formata"
			substep.Schema = map[string]interface{}{"type": "object"}
		}
	}
	return cfg
}

func testTemplates() *template.Template {
	return template.Must(template.New("test").Parse(`
	{{define "layout.html"}}
	  NAV Home Backoffice{{if .ShowAdminLink}} Admin{{end}}{{if .ShowMyOrgLink}} MyOrg{{end}}{{if .ShowAccountSettings}} AccountSettings{{end}} |
	  {{if eq .Body "home_picker_body"}}{{template "home_picker_body" .}}
	  {{else if eq .Body "public_home_body"}}{{template "public_home_body" .}}
	  {{else if eq .Body "signup_body"}}{{template "signup_body" .}}
	  {{else if eq .Body "platform_admin_body"}}{{template "platform_admin_body" .}}
	  {{else if eq .Body "dashboard_body"}}{{template "dashboard_body" .}}
	  {{else if eq .Body "org_admin_body"}}{{template "org_admin_body" .}}
	  {{else if eq .Body "home_body"}}{{template "home_body" .}}
	  {{else if eq .Body "process_body"}}{{template "process_body" .}}
  {{else if eq .Body "dpp_body"}}{{template "dpp_body" .}}
  {{else if eq .Body "org_dpp_body"}}{{template "org_dpp_body" .}}
  {{else if eq .Body "about_body"}}{{template "about_body" .}}
  {{else if eq .Body "backoffice_picker_body"}}{{template "backoffice_picker_body" .}}
  {{else if eq .Body "backoffice_landing_body"}}{{template "backoffice_landing_body" .}}
  {{else if eq .Body "dept_dashboard_body"}}{{template "dept_dashboard_body" .}}
  {{else if eq .Body "dept_process_body"}}{{template "dept_process_body" .}}{{end}}
{{end}}
	{{define "home_picker_body"}}HOME_PICKER GROUPS {{len .Groups}}{{if .ShowCreateStream}} CREATE{{end}}{{end}}
	{{define "public_home_body"}}PUBLIC_HOME{{end}}
	{{define "public_home.html"}}{{template "layout.html" .}}{{end}}
	{{define "signup_body"}}SIGNUP {{.Email}} {{.ErrorKey}}{{end}}
	{{define "signup.html"}}{{template "layout.html" .}}{{end}}
	{{define "platform_admin_body"}}PLATFORM_ADMIN {{.ActivePanel}} {{len .Organizations}} {{.Confirmation}}{{range .Categories}} CAT {{.Name}} {{.IconURL}}{{range .SubCategories}} SUB {{.Name}} {{.IconURL}}{{end}}{{end}}{{if .Error}} {{.Error}}{{end}}{{end}}
	{{define "admin_console"}}ADMIN_CONSOLE {{.Title}} {{.Subtitle}}{{end}}
	{{define "platform_admin_results"}}PLATFORM_ADMIN_RESULTS ORGS {{len .Organizations}} {{.Confirmation}}{{if .Error}} {{.Error}}{{end}}{{end}}
	{{define "platform_admin.html"}}{{template "layout.html" .}}{{end}}
	{{define "home_body"}}HOME{{end}}
	{{define "home.html"}}{{template "layout.html" .}}{{end}}
	{{define "stream.html"}}{{template "layout.html" .}}{{end}}
{{define "dashboard_body"}}DASHBOARD_ME {{.ID}} TODO {{len .TodoActions}} ACTIVE {{len .ActiveProcesses}} DONE {{len .DoneProcesses}}{{end}}
{{define "dashboard.html"}}{{template "layout.html" .}}{{end}}
{{define "dashboard_partial.html"}}{{template "dashboard_body" .}}{{end}}
{{define "org_admin_body"}}ORG_ADMIN {{.Organization.Slug}} ROLES {{len .Roles}} INVITES {{len .Invites}} USERS {{len .Users}} {{range .Users}}{{range .RoleOptions}}{{if .Selected}}ROLE_STYLE {{.Palette}} {{end}}{{end}}{{end}} {{.InviteLink}}{{if .Error}} {{.Error}}{{end}}{{end}}
{{define "org_admin_main"}}ORG_ADMIN_MAIN {{.ActivePanel}}{{end}}
{{define "org_admin.html"}}{{template "layout.html" .}}{{end}}
{{define "process_body"}}PROCESS {{.ProcessID}} {{template "process_content.html" .}}{{end}}
{{define "process_content.html"}}PROCESS_CONTENT {{.ProcessID}} {{.DPPURL}} {{.Detail.Error}}{{with .Detail.SelectedBody}}{{.SubstepID}}{{end}}{{end}}
{{define "process_downloads"}}DOWNLOADS {{.ProcessID}} {{.DPPURL}}{{end}}
{{define "substep_override_editor.html"}}OVERRIDE_EDITOR {{.SubstepID}} {{.FormataArchURL}} {{.SaveURL}} {{.Schema}} {{.UISchema}} {{.Reason}} {{.Error}}{{end}}
{{define "process.html"}}{{template "layout.html" .}}{{end}}
{{define "dpp_body"}}DPP GTIN {{.GTIN}} LOT {{.Lot}} SERIAL {{.Serial}} LINK {{.DigitalLink}} MERKLE {{.Export.Merkle.Root}}{{end}}
{{define "dpp.html"}}{{template "layout.html" .}}{{end}}
{{define "org_dpp_body"}}ORG_DPP GTIN {{.GTIN}} LOT {{.Lot}} SERIAL {{.Serial}} LINK {{.DigitalLink}} NAME {{.ProductName}} SNAPSHOT {{.SnapshotJSON}}{{end}}
{{define "org_dpp.html"}}{{template "layout.html" .}}{{end}}
{{define "about_body"}}ABOUT{{end}}
{{define "about.html"}}{{template "layout.html" .}}{{end}}
{{define "backoffice_picker_body"}}BACKOFFICE_PICKER {{range .Workflows}}{{.Key}}:{{.Name}}{{if .Description}}:{{.Description}}{{end}}:{{.Counts.NotStarted}}/{{.Counts.Started}}/{{.Counts.Terminated}}|{{end}}{{end}}
{{define "backoffice_landing_body"}}BACKOFFICE{{end}}
{{define "backoffice.html"}}{{template "layout.html" .}}{{end}}
{{define "backoffice_landing.html"}}{{template "layout.html" .}}{{end}}
{{define "dept_dashboard_content"}}DASHBOARD {{.CurrentUser.Role}} TODO {{len .TodoActions}} ACTIVE {{len .ActiveProcesses}} DONE {{len .DoneProcesses}}{{end}}
{{define "dept_dashboard_body"}}{{template "dept_dashboard_content" .}}{{end}}
{{define "backoffice_department.html"}}{{template "layout.html" .}}{{end}}
{{define "backoffice_department_partial.html"}}{{template "dept_dashboard_content" .}}{{end}}
{{define "dept_process_body"}}PROCESS_PAGE {{.Error}}{{end}}
{{define "backoffice_process.html"}}{{template "layout.html" .}}{{end}}
{{define "error_banner.html"}}{{if .Error}}ERROR {{.Error}}{{end}}{{end}}
`))
}

func writeTwoSubstepWorkflowConfig(t testHelperT, path, name string) {
	t.Helper()
	content := "workflow:\n" +
		"  name: \"" + name + "\"\n" +
		"  steps:\n" +
		"    - id: \"1\"\n" +
		"      title: \"Step 1\"\n" +
		"      order: 1\n" +
		"      organization: \"org1\"\n" +
		"      substeps:\n" +
		"        - id: \"1.1\"\n" +
		"          title: \"Input 1\"\n" +
		"          order: 1\n" +
		"          roles: [\"dep1\"]\n" +
		"          inputKey: \"value1\"\n" +
		"          inputType: \"formata\"\n" +
		"          schema:\n" +
		"            type: object\n" +
		"        - id: \"1.2\"\n" +
		"          title: \"Input 2\"\n" +
		"          order: 2\n" +
		"          roles: [\"dep1\"]\n" +
		"          inputKey: \"value2\"\n" +
		"          inputType: \"formata\"\n" +
		"          schema:\n" +
		"            type: object\n" +
		"organizations:\n" +
		"  - slug: \"org1\"\n" +
		"    name: \"Organization 1\"\n" +
		"roles:\n" +
		"  - orgSlug: \"org1\"\n" +
		"    slug: \"dep1\"\n" +
		"    name: \"Department 1\"\n" +
		"users:\n" +
		"  - id: \"u1\"\n" +
		"    name: \"User 1\"\n" +
		"    departmentId: \"dep1\"\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp config %s: %v", path, err)
	}
}

type testHelperT interface {
	Helper()
	Fatalf(format string, args ...interface{})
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
	deleteDecide func(user *AccountUser, workflowKey string, createdByUserID string, hasProcesses bool) (bool, error)
	accessDecide func(user *AccountUser, resourceKind, resourceID string, resourceAttr map[string]interface{}, action string) (bool, error)
}

func (f fakeAuthorizer) CanComplete(ctx context.Context, actor Actor, processID string, workflowKey string, sub WorkflowSub, stepOrder int, stepOrgSlug string, sequenceOK bool) (bool, error) {
	if f.decide == nil {
		return true, nil
	}
	return f.decide(actor, processID, workflowKey, sub, stepOrder, stepOrgSlug, sequenceOK)
}

func (f fakeAuthorizer) CanDeleteStream(ctx context.Context, user *AccountUser, workflowKey string, createdByUserID string, hasProcesses bool) (bool, error) {
	if f.deleteDecide == nil {
		return true, nil
	}
	return f.deleteDecide(user, workflowKey, createdByUserID, hasProcesses)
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
	case resourceKind == cerbosResourceCatalog && action == cerbosActionView:
		return user.IsPlatformAdmin || userIsOrgAdmin(user)
	case resourceKind == cerbosResourceFormataBuilder && action == cerbosActionView:
		return user.IsPlatformAdmin || userIsOrgAdmin(user)
	case resourceKind == cerbosResourceFormataBuilder && action == cerbosActionSave:
		return user.IsPlatformAdmin || userIsOrgAdmin(user)
	case resourceKind == "stream" && action == cerbosActionEdit:
		if user.IsPlatformAdmin {
			return true
		}
		if strings.TrimSpace(formataStreamUserID(user)) != strings.TrimSpace(fmt.Sprint(resourceAttr["createdByUserId"])) {
			return false
		}
		hasProcesses, _ := resourceAttr["hasProcesses"].(bool)
		return !hasProcesses
	case resourceKind == "stream" && action == cerbosActionPurge:
		return user.IsPlatformAdmin
	default:
		return false
	}
}

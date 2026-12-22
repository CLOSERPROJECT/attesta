package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestPlatformAdminPanelMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)
	orgsHeading := "<h2>" + testCatalogT(t, "platform_admin_organizations_heading") + "</h2>"
	orgsLead := testCatalogT(t, "platform_admin_organizations_lead")
	addOrg := testCatalogT(t, "platform_admin_add_organization")
	pendingOrgHeading := testCatalogT(t, "my_home_org_requests_heading")

	var out bytes.Buffer
	view := PlatformAdminView{}
	if err := tmpl.ExecuteTemplate(&out, "platform_admin_body", view); err != nil {
		t.Fatalf("render platform_admin_body: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="rail-layout rail-layout-ready"`,
		`class="panel panel-sticky"`,
		`class="sidebar-nav"`,
		`href="/admin/organizations"`,
		`href="/admin/stages"`,
		`href="/admin/categories"`,
		`class="panel rail-layout-main"`,
		`class="panel-section"`,
		`class="panel-head-actions"`,
		`class="panel-heading"`,
		orgsHeading,
		orgsLead,
		`class="btn btn-primary"`,
		addOrg,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in platform_admin_body markup, got:\n%s", want, body)
		}
	}

	if strings.Contains(body, pendingOrgHeading) {
		t.Fatalf("did not expect pending requests block when empty, got:\n%s", body)
	}
	if strings.Contains(body, "organizations found") {
		t.Fatalf("did not expect organizations found count, got:\n%s", body)
	}

	orgsHeadingIdx := strings.Index(body, orgsHeading)
	if orgsHeadingIdx == -1 {
		t.Fatal("expected Organizations heading")
	}
	headIdx := strings.LastIndex(body[:orgsHeadingIdx], `class="panel-head-actions"`)
	headingIdx := strings.LastIndex(body[:orgsHeadingIdx], `class="panel-heading"`)
	descIdx := strings.Index(body[orgsHeadingIdx:], orgsLead)
	btnIdx := strings.Index(body[orgsHeadingIdx:], `onclick="document.getElementById('create-org-dialog').showModal()"`)
	if headIdx == -1 || headingIdx == -1 || descIdx == -1 || btnIdx == -1 {
		t.Fatal("expected panel-head-actions, panel-heading, description, and action button around Organizations")
	}
	descIdx += orgsHeadingIdx
	btnIdx += orgsHeadingIdx
	if !(headIdx < headingIdx && headingIdx < orgsHeadingIdx && orgsHeadingIdx < descIdx && descIdx < btnIdx) {
		t.Fatalf("expected panel-heading with description before action button inside Organizations panel-head-actions block")
	}
}

func TestStreamHomeHeaderHoldsPreviewThenStart(t *testing.T) {
	tmpl := parseTestTemplates(t)
	render := func(view HomeView) string {
		t.Helper()
		view.WorkflowName, view.WorkflowDescription = "Demo workflow", "What it does"
		var out bytes.Buffer
		if err := tmpl.ExecuteTemplate(&out, "home_body", view); err != nil {
			t.Fatalf("render home_body: %v", err)
		}
		return out.String()
	}

	body := render(HomeView{
		PreviewIframeSrc: "/app/demo/preview",
		OrgEventsURL:     "/my/streams/demo/org-events",
		Start:            &StartStreamInstanceView{StartAction: "/my/streams/demo/instance/start"},
		Org:              OrgStreamPageView{LiveRefresh: true},
	})
	assertContainsHTML(t, body, `data-org-events-url="/my/streams/demo/org-events" data-stream-list-live="1"`)
	at := -1
	for _, want := range []string{
		`class="page-header-head"`,
		"<h1>Demo workflow</h1>",
		"<p>What it does</p>",
		`class="page-header-actions"`,
		testCatalogT(t, "stream_chrome_view_preview"),
		`action="/my/streams/demo/instance/start"`,
		`id="stream-dashboard-results"`,
	} {
		next := strings.Index(body, want)
		if next <= at {
			t.Fatalf("%q must come next in the page, got:\n%s", want, body)
		}
		at = next
	}

	bare := render(HomeView{})
	for _, unwanted := range []string{"stream-preview-dialog", "/instance/start", "data-stream-list-live"} {
		if strings.Contains(bare, unwanted) {
			t.Fatalf("a viewer with nothing to preview or start must not get %q, got:\n%s", unwanted, bare)
		}
	}
}

func TestOrgAdminRolesPanelMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)
	rolesHeading := "<h2>" + testCatalogT(t, "org_admin_roles_heading") + "</h2>"
	addRole := testCatalogT(t, "org_admin_add_role_button")

	view := OrgAdminView{
		ActivePanel: "roles",
		Organization: Organization{
			Name: "Acme Org",
			Slug: "acme-org",
		},
		RoleRows: []OrgAdminRoleRow{
			{
				Slug:    "qa-reviewer",
				Name:    "QA Reviewer",
				Palette: "emerald",
			},
		},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "org_admin_body", view); err != nil {
		t.Fatalf("render org_admin_body: %v", err)
	}
	body := out.String()

	rolesStart := strings.Index(body, `id="org-admin-panel-roles"`)
	if rolesStart == -1 {
		t.Fatalf("expected org-admin roles panel section, got:\n%s", body)
	}
	// Include the opening <section ...> which places class before id.
	sectionStart := strings.LastIndex(body[:rolesStart], "<section")
	if sectionStart == -1 {
		t.Fatal("expected opening section tag before roles panel id")
	}
	rolesSection := body[sectionStart:]

	for _, want := range []string{
		`class="panel-section"`,
		`class="panel-head-actions"`,
		`class="panel-heading"`,
		rolesHeading,
		addRole,
		`id="add-role-dialog"`,
		`onclick="document.getElementById('add-role-dialog').showModal()"`,
	} {
		if !strings.Contains(rolesSection, want) {
			t.Fatalf("expected %q in roles panel markup, got:\n%s", want, rolesSection)
		}
	}

	headIdx := strings.Index(rolesSection, `class="panel-head-actions"`)
	headingIdx := strings.Index(rolesSection, `class="panel-heading"`)
	btnIdx := strings.Index(rolesSection, addRole)
	dialogIdx := strings.Index(rolesSection, `id="add-role-dialog"`)
	if headIdx == -1 || headingIdx == -1 || btnIdx == -1 || dialogIdx == -1 {
		t.Fatal("expected panel-head-actions, panel-heading, Add role button, and add-role-dialog in roles section")
	}
	if !(headIdx < headingIdx && headingIdx < btnIdx) {
		t.Fatalf("expected panel-heading before Add role button inside panel-head-actions block")
	}
	if !(btnIdx < dialogIdx) {
		t.Fatalf("expected Add role button before add-role-dialog")
	}
}

func TestOrgAdminMembersPanelAddUserDialogMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)
	cat := loadTestCatalogs(t)[page.DefaultLocale]
	membersHeading := "<h2>" + cat.T("org_admin_members_heading") + "</h2>"
	pendingJoin := cat.T("org_admin_pending_join_heading")
	pendingInvites := cat.T("org_admin_pending_invites_heading")
	orgRoles := cat.T("org_admin_organization_roles_label")
	createInvite := cat.T("org_admin_create_invite")
	addUser := cat.T("org_admin_add_user_button")
	deleteInviteAria := cat.T("org_admin_delete_invite_aria")

	view := OrgAdminView{
		ActivePanel: "members",
		Organization: Organization{
			Name: "Acme Org",
			Slug: "acme-org",
		},
		Roles: []Role{
			{Slug: "qa-reviewer", Name: "QA Reviewer", Palette: "emerald"},
		},
		PendingJoinRequests: []page.JoinRequestRow{
			{ID: "join-1", RequesterEmail: "join@example.com"},
		},
		Invites: []OrgAdminInviteRow{
			{
				MembershipID: "membership-pending",
				Email:        "pending@example.com",
				Status:       "pending",
				Roles: []page.RoleOption{
					{Slug: "qa-reviewer", Name: "QA Reviewer", Palette: "emerald"},
				},
				CreatedAtLabel: "2026-03-20 10:00 UTC",
			},
		},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "org_admin_body", view); err != nil {
		t.Fatalf("render org_admin_body: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`id="add-user-dialog"`,
		`onclick="document.getElementById('add-user-dialog').showModal()"`,
		addUser,
		`name="intent" value="invite"`,
		`name="is_org_admin"`,
		orgRoles,
		createInvite,
		pendingJoin,
		"join@example.com",
		pendingInvites,
		"pending@example.com",
		`data-role-palette="emerald"`,
		"QA Reviewer",
		testCatalogInHTML(t, "org_admin_invited_on") + ": 2026-03-20 10:00 UTC",
		`name="intent" value="delete_invite"`,
		`name="membership_id" value="membership-pending"`,
		`aria-label="` + deleteInviteAria + `"`,
		membersHeading,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in members panel markup, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, `data-value="org-admin"`) {
		t.Fatalf("invite and manage-user role pickers must not list Org admin as a role, got:\n%s", body)
	}

	pendingIdx := strings.Index(body, pendingJoin)
	invitesIdx := strings.Index(body, pendingInvites)
	usersIdx := strings.Index(body, membersHeading)
	if pendingIdx == -1 || invitesIdx == -1 || usersIdx == -1 || !(pendingIdx < invitesIdx && invitesIdx < usersIdx) {
		t.Fatalf("expected pending join, then pending invites, then members heading")
	}

	emptyView := OrgAdminView{
		ActivePanel:  "members",
		Organization: Organization{Name: "Acme Org", Slug: "acme-org"},
	}
	var emptyOut bytes.Buffer
	if err := tmpl.ExecuteTemplate(&emptyOut, "org_admin_body", emptyView); err != nil {
		t.Fatalf("render empty org_admin_body: %v", err)
	}
	emptyBody := emptyOut.String()
	for _, gone := range []string{
		pendingJoin,
		pendingInvites,
		"No pending join requests",
		"No invites yet",
		"Invites I sent",
	} {
		if strings.Contains(emptyBody, gone) {
			t.Fatalf("empty members panel must not contain %q, got:\n%s", gone, emptyBody)
		}
	}
	if !strings.Contains(emptyBody, membersHeading) {
		t.Fatalf("expected Users heading in empty members panel, got:\n%s", emptyBody)
	}
}

func TestLoginPanelMarkup(t *testing.T) {
	byLocale, _ := parseTestLocaleTemplates(t)
	tmpl := byLocale["en"]

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "login_body", LoginView{}); err != nil {
		t.Fatalf("render login_body: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="panel login"`,
		`class="panel-heading"`,
		"<h1>Login</h1>",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in login panel markup, got:\n%s", want, body)
		}
	}

	if strings.Contains(body, `class="panel-head-actions"`) {
		t.Fatalf("heading-only login panel must not use panel-head-actions, got:\n%s", body)
	}
}

func TestVerifyEmailPanelMarkup(t *testing.T) {
	byLocale, cats := parseTestLocaleTemplates(t)
	tmpl := byLocale["en"]
	en := cats["en"]

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "verify_email_body", VerifyEmailView{Email: "waiting@example.com"}); err != nil {
		t.Fatalf("render verify_email_body: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="login-wrapper"`,
		`class="panel login"`,
		"<h1>" + en.T("verify_email_title") + "</h1>",
		`class="input-form"`,
		`value="waiting@example.com"`,
		`class="form-actions form-actions-end"`,
		en.T("verify_email_resend"),
		`data-resend-cooldown`,
		`data-resend-ready`,
		`data-resend-wait`,
		`class="auth-footer"`,
		`action="/logout"`,
		`class="auth-footer-action"`,
		en.T("verify_email_logout"),
		`class="icon-svg`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in verify email panel markup, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, `class="btn btn-outline"`) {
		t.Fatalf("verify logout must use auth-footer link styling, got:\n%s", body)
	}
	waitPrefix := en.T("verify_email_resend_wait_prefix")
	if strings.Contains(body, waitPrefix) && !strings.Contains(body, `data-resend-wait hidden`) {
		t.Fatalf("ready state must keep wait label hidden, got:\n%s", body)
	}
}

func TestVerifyEmailResendCooldownMarkup(t *testing.T) {
	byLocale, cats := parseTestLocaleTemplates(t)
	tmpl := byLocale["en"]

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "verify_email_body", VerifyEmailView{
		Email:                  "waiting@example.com",
		ResendDisabled:         true,
		ResendAvailableAt:      1772366430,
		ResendRemainingSeconds: 42,
	}); err != nil {
		t.Fatalf("render verify_email_body cooldown: %v", err)
	}
	body := out.String()
	waitPrefix := cats["en"].T("verify_email_resend_wait_prefix")
	for _, want := range []string{
		`data-resend-available-at="1772366430"`,
		`disabled`,
		waitPrefix + " ",
		`data-resend-seconds>42`,
		`data-resend-ready hidden`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in cooldown markup, got:\n%s", want, body)
		}
	}
}

func TestLayoutRendersVerifyEmailBody(t *testing.T) {
	byLocale, cats := parseTestLocaleTemplates(t)
	tmpl := byLocale["en"]

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "layout.html", VerifyEmailView{
		Base:  page.Base{Body: "verify_email_body"},
		Email: "waiting@example.com",
	}); err != nil {
		t.Fatalf("render layout verify_email_body: %v", err)
	}
	body := out.String()
	title := cats["en"].T("verify_email_title")
	if !strings.Contains(body, "<h1>"+title+"</h1>") {
		t.Fatalf("layout must render verify_email_body, got:\n%s", body)
	}
	if strings.Contains(body, `href="/login"`) && strings.Contains(body, ">Login</a>") {
		t.Fatalf("signed-out login CTA must not appear on verify waiting path, got:\n%s", body)
	}
}

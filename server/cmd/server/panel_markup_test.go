package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestProcessDownloadsPanelMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := ProcessPageView{
		PageBase:  PageBase{WorkflowPath: "/my/streams/demo"},
		ProcessID: "proc-1",
	}
	if err := tmpl.ExecuteTemplate(&out, "process_downloads", view); err != nil {
		t.Fatalf("render process_downloads: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`id="process-downloads"`,
		`class="panel"`,
		`class="panel-head-actions"`,
		`class="panel-heading"`,
		"<h2>" + testCatalogT(t, "stream_chrome_downloads_heading") + "</h2>",
		testCatalogT(t, "stream_chrome_downloads_lead"),
		`class="btn btn-secondary js-download-link"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in process_downloads markup, got:\n%s", want, body)
		}
	}

	headIdx := strings.Index(body, `class="panel-head-actions"`)
	headingIdx := strings.Index(body, `class="panel-heading"`)
	btnIdx := strings.Index(body, `class="btn btn-secondary js-download-link"`)
	if headIdx == -1 || headingIdx == -1 || btnIdx == -1 {
		t.Fatal("expected panel-head-actions, panel-heading, and action button")
	}
	if !(headIdx < headingIdx && headingIdx < btnIdx) {
		t.Fatalf("expected panel-heading before action button inside panel-head-actions block")
	}
}

func TestProcessDPPPanelMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := ProcessPageView{
		PageBase: PageBase{WorkflowPath: "/my/streams/demo"},
		DPPURL:   "https://example.com/01/01234567890123/10/LOT1/21/SN1",
		DPPGS1:   "01/01234567890123/10/LOT1/21/SN1",
	}
	if err := tmpl.ExecuteTemplate(&out, "process_dpp", view); err != nil {
		t.Fatalf("render process_dpp: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="panel"`,
		`id="process-dpp"`,
		`class="panel-head-actions"`,
		`class="panel-heading"`,
		"<h2>" + testCatalogT(t, "stream_chrome_dpp_panel_heading") + "</h2>",
		testCatalogT(t, "stream_chrome_dpp_panel_lead"),
		`class="btn btn-primary"`,
		testCatalogT(t, "stream_chrome_view_dpp_data"),
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in process_dpp markup, got:\n%s", want, body)
		}
	}

	headIdx := strings.Index(body, `class="panel-head-actions"`)
	headingIdx := strings.Index(body, `class="panel-heading"`)
	btnIdx := strings.Index(body, `class="btn btn-primary"`)
	if headIdx == -1 || headingIdx == -1 || btnIdx == -1 {
		t.Fatal("expected panel-head-actions, panel-heading, and action button")
	}
	if !(headIdx < headingIdx && headingIdx < btnIdx) {
		t.Fatalf("expected panel-heading before action button inside panel-head-actions block")
	}
}

func TestProcessTerminationDetailsPanelMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := StreamTerminationDetailsView{
		Reason:       "Pilot ended early",
		EndedAt:      "2026-03-05T14:30:00Z",
		EndedAtHuman: "2026-03-05 14:30 UTC",
		EndedBy:      "user-1",
		SubstepID:    "2.1",
	}
	if err := tmpl.ExecuteTemplate(&out, "stream_termination_details", view); err != nil {
		t.Fatalf("render stream_termination_details: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="warning warning--rich stream-termination-details"`,
		`class="stream-termination-details-title"`,
		testCatalogT(t, "stream_chrome_ended_early_title"),
		`d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"`,
		">" + testCatalogT(t, "stream_chrome_ended_at_label") + "</dt>",
		"2026-03-05 14:30 UTC",
		">" + testCatalogT(t, "stream_chrome_ended_by_label") + "</dt>",
		"user-1",
		">" + testCatalogT(t, "stream_chrome_current_substep_label") + "</dt>",
		"2.1",
		"Pilot ended early",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in stream_termination_details markup, got:\n%s", want, body)
		}
	}

	if strings.Contains(body, `class="panel"`) || strings.Contains(body, `class="panel-heading"`) {
		t.Fatalf("termination details must use warning banner, not panel, got:\n%s", body)
	}
}

func TestDPPBodyPanelMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := DPPPageView{
		DigitalLink: "https://example.com/01/09506000134352/10/LOT1/21/SN1",
		GTIN:        "09506000134352",
		Lot:         "LOT1",
		Serial:      "SN1",
		Workflow: WorkflowDef{
			Name: "Demo workflow",
		},
		Integrity: DPPIntegrityView{
			Root: DPPIntegrityHashView{
				Full:  "abc123full",
				Short: "abc123",
			},
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "dpp_body", view); err != nil {
		t.Fatalf("render dpp_body: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="page-header-head"`,
		`class="page-header-subtitle"`,
		`class="dpp-page-header-copy"`,
		`class="dpp-ids"`,
		"<h1>",
		"Demo workflow",
		testCatalogT(t, "dpp_chrome_subtitle"),
		`class="page-header-actions"`,
		`class="panel"`,
		`class="btn btn-primary js-share-link"`,
		testCatalogT(t, "dpp_chrome_share_button"),
		testCatalogT(t, "dpp_chrome_gtin_label"),
		"09506000134352",
		testCatalogT(t, "dpp_chrome_serial_label"),
		"SN1",
		`class="dpp-history"`,
		"<h2>" + testCatalogT(t, "dpp_chrome_history_heading") + "</h2>",
		`class="dpp-integrity"`,
		"<h2>" + testCatalogT(t, "dpp_chrome_integrity_heading") + "</h2>",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in dpp_body markup, got:\n%s", want, body)
		}
	}

	if strings.Contains(body, `class="panel-head-actions"`) {
		t.Fatalf("dpp share action must not use panel-head-actions, got:\n%s", body)
	}
	if strings.Contains(body, `class="dpp-overview"`) {
		t.Fatalf("dpp ids must live in page header, not dpp-overview, got:\n%s", body)
	}
	if strings.Contains(body, `class="page-header-titles"`) {
		t.Fatalf("page-header subtitle must be a span inside h1, not page-header-titles, got:\n%s", body)
	}
	if strings.Contains(body, "<h2>Demo workflow</h2>") {
		t.Fatalf("workflow title must live in page header, not overview h2, got:\n%s", body)
	}

	titleIdx := strings.Index(body, "Demo workflow")
	subtitleIdx := strings.Index(body, `class="page-header-subtitle"`)
	copyIdx := strings.Index(body, `class="dpp-page-header-copy"`)
	descIdx := strings.Index(body, testCatalogT(t, "dpp_chrome_lead"))
	idsIdx := strings.Index(body, `class="dpp-ids"`)
	headerActionsIdx := strings.Index(body, `class="page-header-actions"`)
	btnIdx := strings.Index(body, `class="btn btn-primary js-share-link"`)
	historyIdx := strings.Index(body, `class="dpp-history"`)
	integrityIdx := strings.Index(body, `class="dpp-integrity"`)
	if titleIdx == -1 || subtitleIdx == -1 || copyIdx == -1 || descIdx == -1 || idsIdx == -1 || headerActionsIdx == -1 || btnIdx == -1 {
		t.Fatal("expected page-header title, copy (description + ids), and share button")
	}
	if !(titleIdx < subtitleIdx && subtitleIdx < copyIdx && copyIdx < descIdx && descIdx < idsIdx && idsIdx < headerActionsIdx && headerActionsIdx < btnIdx) {
		t.Fatalf("expected title, then copy (description then ids), then page-header-actions")
	}
	if historyIdx == -1 || integrityIdx == -1 || !(btnIdx < historyIdx && historyIdx < integrityIdx) {
		t.Fatalf("expected page header, then dpp-history, then dpp-integrity")
	}
}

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
		`href="/admin/streams"`,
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

func TestStreamHomeBodyPanelMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := HomeView{
		PageBase: PageBase{
			WorkflowKey:  "workflow",
			WorkflowPath: "/my/streams/workflow",
			WorkflowName: "Demo workflow",
		},
		StatusFilter:  "all",
		Sort:          "time_desc",
		FilterOptions: testHomeFilterOptions(),
		ProcessGroups: testHomeActiveProcessGroups(nil, "all", "time_desc", 1),
		ShowPreview:   true,
		LiveUpdates:   true,
		Start: &StartStreamInstanceView{
			DialogID:    "new-instance-dialog",
			StartAction: "/my/streams/workflow/instance/start",
			ReturnPath:  "/my/streams/workflow/",
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "home_body", view); err != nil {
		t.Fatalf("render home_body: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`id="stream-dashboard-results"`,
		`data-stream-list-live="1"`,
		`data-workflow-key="workflow"`,
		`data-workflow-path="/my/streams/workflow"`,
		`class="rail-layout rail-layout-ready"`,
		`class="panel panel-sticky"`,
		`class="stream-status-filter-nav"`,
		`class="stream-status-filter-select"`,
		`class="stream-status-filter-option is-active"`,
		`class="status-tag status-tag-compact"`,
		`data-stream-status="all"`,
		`class="page-header-head"`,
		`class="page-header-actions"`,
		testCatalogT(t, "stream_chrome_view_preview"),
		`id="new-instance-dialog"`,
		`data-start-stream-submit`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in home_body markup, got:\n%s", want, body)
		}
	}

	if strings.Contains(body, `class="panel-head-actions"`) {
		t.Fatalf("stream page header actions must not use panel-head-actions, got:\n%s", body)
	}
	if strings.Contains(body, "<h2>Stream instances</h2>") || strings.Contains(body, "View and manage all instances of this stream") {
		t.Fatalf("stream instances panel heading must be removed, got:\n%s", body)
	}
	if strings.Contains(body, "<h2>Streams</h2>") || strings.Contains(body, "Jump to instances by status") {
		t.Fatalf("streams sidebar panel heading must be removed, got:\n%s", body)
	}

	stickyStart := strings.Index(body, `class="panel panel-sticky"`)
	stickyEnd := strings.Index(body, `class="rail-layout-main home-workflow-panel-main"`)
	if stickyStart == -1 || stickyEnd == -1 || stickyStart >= stickyEnd {
		t.Fatal("expected sticky sidebar before rail-layout-main")
	}
	stickyBlock := body[stickyStart:stickyEnd]
	if strings.Contains(stickyBlock, `class="panel-heading"`) {
		t.Fatalf("sticky sidebar must not include panel-heading, got:\n%s", stickyBlock)
	}

	headerActionsIdx := strings.Index(body, `class="page-header-actions"`)
	previewIdx := strings.Index(body, testCatalogT(t, "stream_chrome_view_preview"))
	startIdx := strings.Index(body, `id="new-instance-dialog"`)
	sidebarIdx := strings.Index(body, `class="panel panel-sticky"`)
	mainIdx := strings.Index(body, `class="rail-layout-main home-workflow-panel-main"`)
	if headerActionsIdx == -1 || previewIdx == -1 || startIdx == -1 || sidebarIdx == -1 || mainIdx == -1 {
		t.Fatal("expected page-header-actions, preview/Start, sidebar panel, and rail-layout-main")
	}
	if !(headerActionsIdx < previewIdx && previewIdx < startIdx && startIdx < sidebarIdx && sidebarIdx < mainIdx) {
		t.Fatalf("expected page-header-actions (with View preview / Start) before sidebar and rail-layout-main")
	}

	railIdx := strings.Index(body, `class="rail-layout rail-layout-ready"`)
	if railIdx == -1 || !(railIdx < sidebarIdx) {
		t.Fatalf("expected rail-layout wrapping sticky sidebar")
	}

	mainStart := strings.Index(body, `class="rail-layout-main home-workflow-panel-main"`)
	mainEnd := strings.Index(body, `class="stream-status-section"`)
	if mainStart == -1 || mainEnd == -1 || mainStart >= mainEnd {
		t.Fatal("expected rail-layout-main wrapping stream status section")
	}
	mainBlock := body[mainStart:mainEnd]
	if strings.Contains(mainBlock, `<section class="panel"`) || strings.Contains(mainBlock, `<section class="panel `) {
		t.Fatalf("rail-layout-main must not wrap instances in section.panel, got:\n%s", mainBlock)
	}
	if strings.Contains(mainBlock, `class="panel-heading"`) {
		t.Fatalf("rail-layout-main must not include panel-heading, got:\n%s", mainBlock)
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
	cat := loadTestCatalogs(t)[defaultLocale]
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
		PendingJoinRequests: []OrgAdminJoinRequestRow{
			{ID: "join-1", RequesterEmail: "join@example.com"},
		},
		Invites: []OrgAdminInviteRow{
			{
				MembershipID: "membership-pending",
				Email:        "pending@example.com",
				Status:       "pending",
				Roles: []OrgAdminRoleOption{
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
		PageBase: PageBase{Body: "verify_email_body"},
		Email:    "waiting@example.com",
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

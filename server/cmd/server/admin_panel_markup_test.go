package main

import (
	"bytes"
	"strings"
	"testing"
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

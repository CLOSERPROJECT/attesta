package main

import (
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestBuildOrgAdminBreadcrumbs(t *testing.T) {
	got := buildOrgAdminBreadcrumbs("members")
	if len(got) != 3 {
		t.Fatalf("len(Items) = %d, want 3", len(got))
	}
	if got[0].Label.Key != "chrome_dashboard" || got[0].Href != page.HomePath {
		t.Fatalf("root = %+v", got[0])
	}
	if got[1].Label.Key != "chrome_breadcrumb_org_admin" || got[1].Href != page.OrganizationPath("profile") {
		t.Fatalf("middle = %+v", got[1])
	}
	if got[2].Label.Key != "admin_console_nav_members" || got[2].Href != page.OrganizationPath("members") || !got[2].Current {
		t.Fatalf("section = %+v", got[2])
	}
}

func TestBuildOrgAdminBreadcrumbsSections(t *testing.T) {
	cases := map[string]struct {
		labelKey string
		href     string
	}{
		"profile": {labelKey: "admin_console_nav_profile", href: "/my/organization/profile"},
		"roles":   {labelKey: "admin_console_nav_roles", href: "/my/organization/roles"},
		"members": {labelKey: "admin_console_nav_members", href: "/my/organization/members"},
		"":        {labelKey: "admin_console_nav_profile", href: "/my/organization/profile"},
		"other":   {labelKey: "admin_console_nav_profile", href: "/my/organization/profile"},
	}
	for panel, want := range cases {
		got := buildOrgAdminBreadcrumbs(panel)
		if got[2].Label.Key != want.labelKey || got[2].Href != want.href {
			t.Fatalf("panel %q: got %+v, want labelKey=%q href=%q", panel, got[2], want.labelKey, want.href)
		}
		if href := orgAdminSectionHref(panel); href != want.href {
			t.Fatalf("orgAdminSectionHref(%q) = %q, want %q", panel, href, want.href)
		}
	}
}

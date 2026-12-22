package main

import (
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func titledStage(key, title string) Stage {
	return Stage{Org: "acme", Key: key, Config: org.OrgConfig{Stream: &org.StreamConfig{Title: title}}}
}

func TestStageBreadcrumbs(t *testing.T) {
	got := stageBreadcrumbs(titledStage("wf-a", "Alpha Stream"))
	if len(got) != 2 {
		t.Fatalf("len(Items) = %d, want 2", len(got))
	}
	if got[0].Label.Key != "chrome_dashboard" || got[0].Href != page.HomePath {
		t.Fatalf("root = %+v", got[0])
	}
	if got[1].Label.Key != "stream_breadcrumb_stream" || got[1].Label.Args[1] != "Alpha Stream" || got[1].Href != stagePath("wf-a") || !got[1].Current {
		t.Fatalf("current = %+v", got[1])
	}
}

func TestStageBreadcrumbsFallBackToKey(t *testing.T) {
	got := stageBreadcrumbs(titledStage("wf-a", "  "))
	if got[1].Label.Args[1] != "wf-a" {
		t.Fatalf("label = %q, want the key", got[1].Label.Args[1])
	}
}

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

func TestBuildPlatformAdminBreadcrumbs(t *testing.T) {
	cases := map[string]struct {
		labelKey string
		href     string
	}{
		"organizations": {labelKey: "admin_console_nav_organizations", href: "/admin/organizations"},
		"":              {labelKey: "admin_console_nav_organizations", href: "/admin/organizations"},
		"other":         {labelKey: "admin_console_nav_organizations", href: "/admin/organizations"},
		"stages":        {labelKey: "admin_console_nav_stages", href: "/admin/stages"},
		"categories":    {labelKey: "admin_console_nav_categories", href: "/admin/categories"},
	}
	for panel, want := range cases {
		got := buildPlatformAdminBreadcrumbs(panel)
		if len(got) != 3 {
			t.Fatalf("panel %q: len(Items) = %d, want 3", panel, len(got))
		}
		if got[0].Label.Key != "chrome_dashboard" || got[0].Href != page.HomePath {
			t.Fatalf("panel %q: root = %+v", panel, got[0])
		}
		if got[1].Label.Key != "chrome_breadcrumb_platform_admin" || got[1].Href != page.AdminPath("") || got[1].Current {
			t.Fatalf("panel %q: middle = %+v", panel, got[1])
		}
		if got[2].Label.Key != want.labelKey || got[2].Href != want.href || !got[2].Current {
			t.Fatalf("panel %q: section = %+v, want labelKey=%q href=%q", panel, got[2], want.labelKey, want.href)
		}
	}
}

func TestReadOnlyBreadcrumbsStage(t *testing.T) {
	streamHref := strings.TrimSuffix(readOnlyStagePath(org.Scope{Org: "acme", Stream: "wf-a"}), "/")
	got := readOnlyBreadcrumbs(titledStage("wf-a", "Alpha Stream"))
	if len(got) != 4 {
		t.Fatalf("len(Items) = %d, want 4", len(got))
	}
	if got[0].Label.Key != "chrome_dashboard" || got[0].Href != page.HomePath {
		t.Fatalf("root = %+v", got[0])
	}
	if got[1].Label.Key != "chrome_breadcrumb_platform_admin" || got[1].Href != page.AdminPath("") {
		t.Fatalf("platform = %+v", got[1])
	}
	if got[2].Label.Key != "admin_console_nav_stages" || got[2].Href != page.AdminPath("stages") {
		t.Fatalf("stages = %+v", got[2])
	}
	if got[3].Label.Key != "stream_breadcrumb_stream" || got[3].Label.Args[1] != "Alpha Stream" || got[3].Href != streamHref || !got[3].Current {
		t.Fatalf("current = %+v", got[3])
	}
}

func TestReadOnlyBreadcrumbsInstance(t *testing.T) {
	wantStream := strings.TrimSuffix(readOnlyStagePath(org.Scope{Org: "acme", Stream: "wf-a"}), "/")
	wantInst := readOnlyInstancePath(org.Scope{Org: "acme", Stream: "wf-a"}, "inst-1")
	got := readOnlyInstanceBreadcrumbs(titledStage("wf-a", "Alpha Stream"), "inst-1", "Batch 1")
	if len(got) != 5 {
		t.Fatalf("len(Items) = %d, want 5", len(got))
	}
	if got[3].Label.Key != "stream_breadcrumb_stream" || got[3].Label.Args[1] != "Alpha Stream" || got[3].Href != wantStream {
		t.Fatalf("stream crumb = %+v", got[3])
	}
	if got[4].Label.Key != "stream_breadcrumb_instance" || got[4].Label.Args[1] != "Batch 1" || got[4].Href != wantInst || !got[4].Current {
		t.Fatalf("instance crumb = %+v", got[4])
	}
}

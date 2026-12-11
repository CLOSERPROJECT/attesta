package main

import (
	"strings"
	"testing"
)

func TestBuildStreamBreadcrumbs(t *testing.T) {
	got := buildStreamBreadcrumbs("wf-a", "Alpha Stream")
	if len(got.Items) != 2 {
		t.Fatalf("len(Items) = %d, want 2", len(got.Items))
	}
	if got.Items[0].Label.Key != "chrome_dashboard" || got.Items[0].Href != appHomePath {
		t.Fatalf("root = %+v", got.Items[0])
	}
	if got.Items[1].Label.Key != "stream_breadcrumb_stream" || got.Items[1].Label.Args[1] != "Alpha Stream" || got.Items[1].Href != streamPath("wf-a") || !got.Items[1].Current {
		t.Fatalf("current = %+v", got.Items[1])
	}
}

func TestBuildStreamBreadcrumbsFallsBackToKey(t *testing.T) {
	got := buildStreamBreadcrumbs("wf-a", "  ")
	if got.Items[1].Label.Args[1] != "wf-a" {
		t.Fatalf("label = %q, want workflow key", got.Items[1].Label.Args[1])
	}
}

func TestBuildProcessBreadcrumbsUsesInstanceName(t *testing.T) {
	got := buildProcessBreadcrumbs("wf-a", "Alpha Stream", "Batch 1", "abc123")
	if len(got.Items) != 3 {
		t.Fatalf("len(Items) = %d, want 3", len(got.Items))
	}
	if got.Items[0].Label.Key != "chrome_dashboard" || got.Items[0].Href != appHomePath {
		t.Fatalf("root = %+v", got.Items[0])
	}
	if got.Items[1].Label.Key != "stream_breadcrumb_stream" || got.Items[1].Label.Args[1] != "Alpha Stream" || got.Items[1].Href != streamPath("wf-a") {
		t.Fatalf("stream crumb = %+v", got.Items[1])
	}
	if got.Items[2].Label.Key != "stream_breadcrumb_instance" || got.Items[2].Label.Args[1] != "Batch 1" || got.Items[2].Href != streamInstancePath("wf-a", "abc123") || !got.Items[2].Current {
		t.Fatalf("instance crumb = %+v", got.Items[2])
	}
}

func TestBuildProcessBreadcrumbsFallsBackToProcessID(t *testing.T) {
	got := buildProcessBreadcrumbs("wf-a", "Alpha Stream", "", "abc123")
	if got.Items[2].Label.Args[1] != "abc123" {
		t.Fatalf("label = %q", got.Items[2].Label.Args[1])
	}
}

func TestBuildOrgAdminBreadcrumbs(t *testing.T) {
	got := buildOrgAdminBreadcrumbs("members")
	if len(got.Items) != 3 {
		t.Fatalf("len(Items) = %d, want 3", len(got.Items))
	}
	if got.Items[0].Label.Key != "chrome_dashboard" || got.Items[0].Href != appHomePath {
		t.Fatalf("root = %+v", got.Items[0])
	}
	if got.Items[1].Label.Key != "chrome_breadcrumb_org_admin" || got.Items[1].Href != organizationPath("profile") {
		t.Fatalf("middle = %+v", got.Items[1])
	}
	if got.Items[2].Label.Key != "admin_console_nav_members" || got.Items[2].Href != organizationPath("members") || !got.Items[2].Current {
		t.Fatalf("section = %+v", got.Items[2])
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
		if got.Items[2].Label.Key != want.labelKey || got.Items[2].Href != want.href {
			t.Fatalf("panel %q: got %+v, want labelKey=%q href=%q", panel, got.Items[2], want.labelKey, want.href)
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
		"streams":       {labelKey: "admin_console_nav_streams", href: "/admin/streams"},
		"categories":    {labelKey: "admin_console_nav_categories", href: "/admin/categories"},
	}
	for panel, want := range cases {
		got := buildPlatformAdminBreadcrumbs(panel)
		if len(got.Items) != 3 {
			t.Fatalf("panel %q: len(Items) = %d, want 3", panel, len(got.Items))
		}
		if got.Items[0].Label.Key != "chrome_dashboard" || got.Items[0].Href != appHomePath {
			t.Fatalf("panel %q: root = %+v", panel, got.Items[0])
		}
		if got.Items[1].Label.Key != "chrome_breadcrumb_platform_admin" || got.Items[1].Href != adminPath("") || got.Items[1].Current {
			t.Fatalf("panel %q: middle = %+v", panel, got.Items[1])
		}
		if got.Items[2].Label.Key != want.labelKey || got.Items[2].Href != want.href || !got.Items[2].Current {
			t.Fatalf("panel %q: section = %+v, want labelKey=%q href=%q", panel, got.Items[2], want.labelKey, want.href)
		}
	}
}

func TestBuildAdminChromeBreadcrumbsStream(t *testing.T) {
	streamHref := strings.TrimSuffix(adminFormataStreamPath("abc123"), "/")
	got := buildAdminChromeBreadcrumbs(streamHref, "Alpha Stream", "abc123", "", "", "")
	if len(got.Items) != 4 {
		t.Fatalf("len(Items) = %d, want 4", len(got.Items))
	}
	if got.Items[0].Label.Key != "chrome_dashboard" || got.Items[0].Href != appHomePath {
		t.Fatalf("root = %+v", got.Items[0])
	}
	if got.Items[1].Label.Key != "chrome_breadcrumb_platform_admin" || got.Items[1].Href != adminPath("") {
		t.Fatalf("platform = %+v", got.Items[1])
	}
	if got.Items[2].Label.Key != "admin_console_nav_streams" || got.Items[2].Href != adminPath("streams") {
		t.Fatalf("streams = %+v", got.Items[2])
	}
	wantHref := strings.TrimSuffix(adminFormataStreamPath("abc123"), "/")
	if got.Items[3].Label.Key != "stream_breadcrumb_stream" || got.Items[3].Label.Args[1] != "Alpha Stream" || got.Items[3].Href != wantHref || !got.Items[3].Current {
		t.Fatalf("current = %+v", got.Items[3])
	}
}

func TestBuildAdminChromeBreadcrumbsInstance(t *testing.T) {
	wantStream := strings.TrimSuffix(adminOrgStreamPath("acme", "wf-a"), "/")
	wantInst := adminOrgStreamInstancePath("acme", "wf-a", "inst-1")
	got := buildAdminChromeBreadcrumbs(wantStream, "Alpha Stream", "wf-a", wantInst, "Batch 1", "inst-1")
	if len(got.Items) != 5 {
		t.Fatalf("len(Items) = %d, want 5", len(got.Items))
	}
	if got.Items[3].Label.Key != "stream_breadcrumb_stream" || got.Items[3].Label.Args[1] != "Alpha Stream" || got.Items[3].Href != wantStream {
		t.Fatalf("stream crumb = %+v", got.Items[3])
	}
	if got.Items[4].Label.Key != "stream_breadcrumb_instance" || got.Items[4].Label.Args[1] != "Batch 1" || got.Items[4].Href != wantInst || !got.Items[4].Current {
		t.Fatalf("instance crumb = %+v", got.Items[4])
	}
}

func TestBuildAdminChromeBreadcrumbsOrgStream(t *testing.T) {
	streamHref := strings.TrimSuffix(adminOrgStreamPath("acme", "wf-a"), "/")
	got := buildAdminChromeBreadcrumbs(streamHref, "Alpha Stream", "wf-a", "", "", "")
	if got.Items[3].Href != streamHref || !got.Items[3].Current {
		t.Fatalf("stream crumb = %+v", got.Items[3])
	}
}

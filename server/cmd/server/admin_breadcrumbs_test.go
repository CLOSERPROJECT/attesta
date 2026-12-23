package main

import (
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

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

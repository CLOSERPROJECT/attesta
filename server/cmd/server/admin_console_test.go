package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestHTMXTargetIDNilRequest(t *testing.T) {
	t.Parallel()
	if got := page.HTMXTarget(nil); got != "" {
		t.Fatalf("htmxTargetID(nil) = %q, want empty", got)
	}
}

func TestWantsAdminConsolePartial(t *testing.T) {
	t.Parallel()

	full := httptest.NewRequest(http.MethodGet, "/admin/organizations", nil)
	if page.WantsConsole(full) {
		t.Fatal("non-HTMX must be false")
	}

	results := httptest.NewRequest(http.MethodGet, "/admin/organizations?q=a", nil)
	results.Header.Set("HX-Request", "true")
	results.Header.Set("HX-Target", "platform-admin-results")
	if page.WantsConsole(results) {
		t.Fatal("orgs search HTMX must stay on results partial")
	}

	console := httptest.NewRequest(http.MethodGet, "/admin/categories", nil)
	console.Header.Set("HX-Request", "true")
	console.Header.Set("HX-Target", "admin-console")
	if !page.WantsConsole(console) {
		t.Fatal("sidebar soft-nav must request admin_console partial")
	}
}

func TestPlatformAdminConsoleNav(t *testing.T) {
	t.Parallel()
	view := PlatformAdminView{ActivePanel: "categories", Breadcrumbs: buildPlatformAdminBreadcrumbs("categories")}
	c := platformAdminConsole(view)
	if c.MainTemplate != "platform_admin_main" {
		t.Fatalf("MainTemplate = %q", c.MainTemplate)
	}
	if len(c.NavItems) != 4 {
		t.Fatalf("unexpected nav length: %+v", c.NavItems)
	}
	if c.NavItems[0].TitleKey != "admin_console_nav_organizations" || c.NavItems[0].Href != "/admin/organizations" || c.NavItems[0].Active {
		t.Fatalf("unexpected Organizations nav: %+v", c.NavItems[0])
	}
	if c.NavItems[1].TitleKey != "admin_console_nav_streams" || c.NavItems[1].Href != "/admin/streams" || c.NavItems[1].Active {
		t.Fatalf("unexpected Streams nav: %+v", c.NavItems[1])
	}
	if c.NavItems[2].TitleKey != "admin_console_nav_stages" || c.NavItems[2].Href != "/admin/stages" || c.NavItems[2].Active {
		t.Fatalf("unexpected Stages nav: %+v", c.NavItems[2])
	}
	if c.NavItems[3].TitleKey != "admin_console_nav_categories" || c.NavItems[3].Href != "/admin/categories" || !c.NavItems[3].Active {
		t.Fatalf("unexpected Categories nav: %+v", c.NavItems[3])
	}
	if c.NavHeadingKey != "admin_console_nav_heading_platform" {
		t.Fatalf("NavHeadingKey = %q", c.NavHeadingKey)
	}
	if c.NavItems[3].Icon != "icon-layout-grid" {
		t.Fatalf("Categories nav Icon = %q", c.NavItems[3].Icon)
	}
	if c.NavItems[0].HasAttention {
		t.Fatal("Organizations soft-nav must not light Attention without HasOrgCreationAttention")
	}

	stages := platformAdminConsole(PlatformAdminView{ActivePanel: "stages"})
	if !stages.NavItems[2].Active || stages.NavItems[0].Active || stages.NavItems[1].Active || stages.NavItems[3].Active {
		t.Fatalf("stages panel must mark only Stages active: %+v", stages.NavItems)
	}
	if stages.NavItems[2].Icon != "icon-list" {
		t.Fatalf("Stages nav Icon = %q", stages.NavItems[2].Icon)
	}

	withOrgCreation := PlatformAdminView{
		Base:        page.Base{Attention: page.Attention{HasOrgCreationAttention: true}},
		ActivePanel: "organizations",
	}
	orgs := platformAdminConsole(withOrgCreation)
	if !orgs.NavItems[0].HasAttention || orgs.NavItems[0].TitleKey != "admin_console_nav_organizations" {
		t.Fatalf("Organizations soft-nav should carry org-creation Attention: %+v", orgs.NavItems[0])
	}
	if !orgs.NavItems[0].Active || orgs.NavItems[1].Active || orgs.NavItems[2].Active || orgs.NavItems[3].Active {
		t.Fatalf("organizations panel must mark only Organizations active: %+v", orgs.NavItems)
	}
}

func TestOrgAdminConsoleNav(t *testing.T) {
	t.Parallel()
	view := OrgAdminView{ActivePanel: "roles", Breadcrumbs: buildOrgAdminBreadcrumbs("roles")}
	c := orgAdminConsole(view)
	if c.MainTemplate != "org_admin_main" {
		t.Fatalf("MainTemplate = %q", c.MainTemplate)
	}
	if c.NavHeadingKey != "admin_console_nav_heading_org" {
		t.Fatalf("org admin NavHeading = %q", c.NavHeadingKey)
	}
	if len(c.NavItems) != 3 || !c.NavItems[1].Active || c.NavItems[1].Href != page.OrganizationPath("roles") {
		t.Fatalf("unexpected nav: %+v", c.NavItems)
	}
	if c.NavItems[2].HasAttention {
		t.Fatal("Members soft-nav must not light Attention without HasJoinRequestAttention")
	}

	defaultPanel := orgAdminConsole(OrgAdminView{})
	if !defaultPanel.NavItems[0].Active || defaultPanel.NavItems[0].TitleKey != "admin_console_nav_profile" {
		t.Fatalf("empty ActivePanel must default to profile: %+v", defaultPanel.NavItems)
	}

	withJoin := OrgAdminView{
		Base:        page.Base{Attention: page.Attention{HasJoinRequestAttention: true}},
		ActivePanel: "members",
	}
	members := orgAdminConsole(withJoin)
	if !members.NavItems[2].HasAttention || members.NavItems[2].TitleKey != "admin_console_nav_members" {
		t.Fatalf("Members soft-nav should carry Join-request Attention: %+v", members.NavItems[2])
	}
}

func TestOrganizationDialogAutoOpenUnknownAction(t *testing.T) {
	t.Parallel()
	view := PlatformAdminView{
		OrganizationDialogAction: "unknown",
		OrganizationError:        "boom",
		OrganizationDialogSlug:   "acme",
	}
	if view.OrganizationDialogAutoOpen("unknown", "acme") {
		t.Fatal("unknown dialog action must not auto-open")
	}
}

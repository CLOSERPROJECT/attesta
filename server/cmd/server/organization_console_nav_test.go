package main

import (
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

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

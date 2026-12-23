package main

import "testing"

func TestPlatformAdminViewOrganizationDialogAutoOpen(t *testing.T) {
	create := PlatformAdminView{
		OrganizationError:        "slug taken",
		OrganizationDialogAction: "create",
	}
	if !create.OrganizationDialogAutoOpen("create", "") {
		t.Fatal("expected create dialog")
	}

	invite := PlatformAdminView{
		InviteError:              "bad email",
		OrganizationDialogAction: "invite",
		OrganizationDialogSlug:   "acme",
	}
	if !invite.OrganizationDialogAutoOpen("invite", "acme") {
		t.Fatal("expected invite dialog")
	}
	if invite.OrganizationDialogAutoOpen("invite", "other") {
		t.Fatal("did not expect invite dialog for other slug")
	}

	edit := PlatformAdminView{
		OrganizationError:        "bad name",
		OrganizationDialogAction: "edit",
		OrganizationDialogSlug:   "acme",
	}
	if !edit.OrganizationDialogAutoOpen("edit", "acme") {
		t.Fatal("expected edit dialog")
	}
	if edit.OrganizationDialogAutoOpen("delete", "acme") {
		t.Fatal("did not expect delete dialog while action is edit")
	}
}

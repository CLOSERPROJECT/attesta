package main

import (
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestOrgPendingRowFromInvite(t *testing.T) {
	got := orgPendingRowFromInvite(OrgAdminInviteRow{
		Email:          " pending@example.com ",
		CreatedAtLabel: " 2026-03-21 11:00 UTC ",
		Roles: []page.RoleOption{
			{Slug: "approver", Name: "Approver", Palette: "orange"},
		},
	})
	if got.Email != "pending@example.com" || got.DateLabelKey != "org_admin_invited_on" || got.Date != "2026-03-21 11:00 UTC" {
		t.Fatalf("unexpected invite row: %#v", got)
	}
	if len(got.Roles) != 1 || got.Roles[0].Name != "Approver" {
		t.Fatalf("unexpected invite roles: %#v", got.Roles)
	}
}

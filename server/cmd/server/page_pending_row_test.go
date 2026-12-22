package main

import "testing"

func TestOrgPendingRowFromJoinRequest(t *testing.T) {
	got := orgPendingRowFromJoinRequest(OrgAdminJoinRequestRow{
		RequesterEmail: " join@example.com ",
		CreatedAt:      " 2026-03-20 10:00 UTC ",
		Roles: []RolesPickerOption{
			{Slug: "qa-reviewer", Name: "QA Reviewer", Palette: "emerald"},
		},
	})
	if got.Email != "join@example.com" || got.DateLabelKey != "org_admin_requested_on" || got.Date != "2026-03-20 10:00 UTC" {
		t.Fatalf("unexpected join row: %#v", got)
	}
	if got.Roles.Size != "sm" || len(got.Roles.Pills) != 1 || got.Roles.Pills[0].Label != "QA Reviewer" {
		t.Fatalf("unexpected join roles: %#v", got.Roles)
	}
}

func TestRolePillRowFromOrgAdminOptions(t *testing.T) {
	got := rolePillRowFromOrgAdminOptions([]RolesPickerOption{
		{Slug: "qa", Name: "QA Reviewer", Palette: "emerald"},
		{Slug: " ", Name: "", Palette: "red"},
	}, "lg")
	if got.Size != "lg" || len(got.Pills) != 1 || got.Pills[0].Label != "QA Reviewer" {
		t.Fatalf("unexpected row: %#v", got)
	}
}

func TestRolePillRowSelectedFromOrgAdminOptions(t *testing.T) {
	got := rolePillRowSelectedFromOrgAdminOptions([]RolesPickerOption{
		{Slug: "qa", Name: "QA", Palette: "emerald", Selected: true},
		{Slug: "ops", Name: "Ops", Palette: "orange", Selected: false},
	}, "sm")
	if got.Size != "sm" || len(got.Pills) != 1 || got.Pills[0].Label != "QA" {
		t.Fatalf("unexpected selected row: %#v", got)
	}
}

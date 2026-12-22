package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestOrgPendingRowTemplate(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := page.PendingRow{
		Email:        "member@example.com",
		DateLabelKey: "org_admin_requested_on",
		Date:         "2026-03-20 10:00 UTC",
		Roles: page.RolePillRow{
			Size: "sm",
			Pills: []page.RolePill{
				{Label: "QA Reviewer", Palette: "emerald"},
			},
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "org_pending_row", view); err != nil {
		t.Fatalf("render org_pending_row: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="list-row-main list-row-main-stack"`,
		"member@example.com",
		`class="role-pill-row"`,
		`data-role-palette="emerald"`,
		"QA Reviewer",
		testCatalogInHTML(t, "org_admin_requested_on") + ": 2026-03-20 10:00 UTC",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in org_pending_row, got:\n%s", want, body)
		}
	}
}

func TestOrgPendingRowTemplateOmitsEmptyDate(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	view := page.PendingRow{
		Email:        "member@example.com",
		DateLabelKey: "org_admin_invited_on",
	}
	if err := tmpl.ExecuteTemplate(&out, "org_pending_row", view); err != nil {
		t.Fatalf("render org_pending_row: %v", err)
	}
	body := out.String()
	if strings.Contains(body, testCatalogInHTML(t, "org_admin_invited_on")) {
		t.Fatalf("empty date must omit date label, got:\n%s", body)
	}
}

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
	if got.Roles.Size != "sm" || len(got.Roles.Pills) != 1 || got.Roles.Pills[0].Label != "Approver" {
		t.Fatalf("unexpected invite roles: %#v", got.Roles)
	}
}

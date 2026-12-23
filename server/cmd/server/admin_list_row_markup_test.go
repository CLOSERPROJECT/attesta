package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestPlatformAdminListRowMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := PlatformAdminView{
		Organizations: []PlatformAdminOrganizationRow{
			{
				Name:                    "Accepted Org",
				Slug:                    "accepted",
				OrgAdminStatus:          "pa_status_org_admin_accepted",
				OrgAdminStatusClassName: "accepted",
			},
		},
		PendingOrgCreationRequests: []page.OrganizationRequestRow{
			{
				ID:             "req-1",
				ProposedName:   "Fresh Org",
				ProposedSlug:   "fresh-org",
				RequesterEmail: "newbie@example.com",
				CreatedAt:      "2026-03-01 12:00 UTC",
			},
		},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "platform_admin_results", view); err != nil {
		t.Fatalf("render platform_admin_results: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="list-rows"`,
		`class="list-row"`,
		`class="list-row-main"`,
		`class="list-row-actions"`,
		`class="platform-admin-item-copy"`,
		`class="platform-admin-item-name"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in platform admin markup, got:\n%s", want, body)
		}
	}

	for _, legacy := range []string{
		`class="platform-admin-list"`,
		`class="platform-admin-item"`,
		`class="platform-admin-item-main"`,
		`class="user-actions"`,
	} {
		if strings.Contains(body, legacy) {
			t.Fatalf("did not expect legacy class %q in platform admin markup", legacy)
		}
	}

	var pendingOut bytes.Buffer
	if err := tmpl.ExecuteTemplate(&pendingOut, "platform_admin_main", view); err != nil {
		t.Fatalf("render platform_admin_main: %v", err)
	}
	pendingBody := pendingOut.String()
	for _, want := range []string{
		`class="list-row-main list-row-main-stack"`,
		`aria-label="` + testCatalogT(t, "my_home_approve_aria") + `"`,
		`aria-label="` + testCatalogT(t, "my_home_reject_aria") + `"`,
		`name="intent" value="approve_org_creation"`,
		`name="intent" value="reject_org_creation"`,
		"Fresh Org",
	} {
		if !strings.Contains(pendingBody, want) {
			t.Fatalf("expected %q in pending org creation markup, got:\n%s", want, pendingBody)
		}
	}
	for _, legacy := range []string{
		`>Approve</button>`,
		`>Reject</button>`,
	} {
		if strings.Contains(pendingBody, legacy) {
			t.Fatalf("did not expect labeled approve/reject button %q; use icon buttons", legacy)
		}
	}
}

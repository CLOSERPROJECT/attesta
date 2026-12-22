package main

import (
	"bytes"
	"net/url"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestFormRequestsOrgAdmin(t *testing.T) {
	if formRequestsOrgAdmin(nil) {
		t.Fatal("nil form must not request Org admin")
	}
	for _, raw := range []string{"1", "true", "ON", "yes"} {
		if !formRequestsOrgAdmin(url.Values{"is_org_admin": {raw}}) {
			t.Fatalf("expected Org admin for %q", raw)
		}
	}
	if formRequestsOrgAdmin(url.Values{"is_org_admin": {"0"}}) {
		t.Fatal("0 must not request Org admin")
	}
}

func TestOnboardingJoinDialogDisablesSubmitUntilRoles(t *testing.T) {
	tmpl := parseTestTemplates(t)
	view := OnboardingJoinView{
		SelectedOrgSlug:  "acme",
		SelectedOrgName:  "Acme Org",
		SelectedOrgRoles: []page.RoleOption{{Slug: "viewer", Name: "Viewer", Palette: "sky"}},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "onboarding_join_dialog", view); err != nil {
		t.Fatalf("render onboarding_join_dialog: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`data-role-picker-require-selection`,
		`data-role-picker-submit`,
		`data-role-palette="sky"`,
		`disabled`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in join dialog, got: %s", want, body)
		}
	}
	if strings.Contains(body, "Viewer (viewer)") {
		t.Fatalf("join dialog must use role pills, got: %s", body)
	}
}

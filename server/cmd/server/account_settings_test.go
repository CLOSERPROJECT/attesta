package main

import (
	"bytes"

	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestLayoutAccountSettingsMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)
	chrome := loadTestCatalogs(t)[defaultLocale]
	var rendered bytes.Buffer
	view := page.Base{AccountMenu: page.AccountMenu{
		ShowLogout:          true,
		ShowAccountSettings: true,
		AccountOrgName:      "Acme Org",
		LeavePath:           "/my/leave-organization",
		CanLeave:            true,
	}}
	if err := tmpl.ExecuteTemplate(&rendered, "layout.html", view); err != nil {
		t.Fatalf("ExecuteTemplate() error = %v", err)
	}
	body := rendered.String()
	for _, want := range []string{
		chrome.T("chrome_account_settings"),
		`id="account-settings-dialog"`,
		`class="dialog-head dialog-head-ruled"`,
		`class="u-flex-center u-justify-between u-gap-4"`,
		`id="leave-organization-dialog"`,
		`action="/my/leave-organization"`,
		`class="dialog"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in layout, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, "list-row") || strings.Contains(body, "role-pill") || strings.Contains(body, "data-role-palette") {
		t.Fatalf("account settings must not use list-row or role badges, got:\n%s", body)
	}
	if strings.Contains(body, `href="/my/organization"`) && !strings.Contains(body, `href="/my/organization/profile"`) {
		t.Fatalf("bare /my/organization link must not appear, got:\n%s", body)
	}
}

func TestLayoutAccountSettingsLeaveBlocked(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var rendered bytes.Buffer
	view := page.Base{AccountMenu: page.AccountMenu{
		ShowLogout:          true,
		ShowAccountSettings: true,
		AccountOrgName:      "Acme Org",
		CanLeave:            false,
		LeaveReason:         "You're the only Org admin. Add another before leaving.",
	}}
	if err := tmpl.ExecuteTemplate(&rendered, "layout.html", view); err != nil {
		t.Fatalf("ExecuteTemplate() error = %v", err)
	}
	body := rendered.String()
	if strings.Contains(body, `id="leave-organization-dialog"`) {
		t.Fatal("blocked leave must not render confirm dialog")
	}
	if !strings.Contains(body, `disabled`) || !strings.Contains(body, "only Org admin") {
		t.Fatalf("expected disabled leave + reason, got:\n%s", body)
	}
}

func TestLayoutMyOrgLinkPointsToProfile(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var rendered bytes.Buffer
	view := page.Base{AccountMenu: page.AccountMenu{
		ShowLogout:    true,
		ShowMyOrgLink: true,
	}}
	if err := tmpl.ExecuteTemplate(&rendered, "layout.html", view); err != nil {
		t.Fatalf("ExecuteTemplate() error = %v", err)
	}
	body := rendered.String()
	if !strings.Contains(body, `href="/my/organization/profile"`) {
		t.Fatalf("expected My organization link to profile, got:\n%s", body)
	}
	if strings.Contains(body, loadTestCatalogs(t)[defaultLocale].T("chrome_account_settings")) {
		t.Fatalf("ShowMyOrgLink alone must not imply Account settings, got:\n%s", body)
	}
}

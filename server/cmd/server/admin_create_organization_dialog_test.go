package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestPlatformAdminCreateOrgDialogMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := PlatformAdminView{}
	if err := tmpl.ExecuteTemplate(&out, "platform_admin_body", view); err != nil {
		t.Fatalf("render platform_admin_body: %v", err)
	}
	body := out.String()

	dialogStart := strings.Index(body, `id="create-org-dialog"`)
	if dialogStart == -1 {
		t.Fatalf("expected create-org dialog, got:\n%s", body)
	}
	dialogEnd := strings.Index(body[dialogStart:], `</dialog>`)
	if dialogEnd == -1 {
		t.Fatal("expected closing dialog tag for create-org dialog")
	}
	dialog := body[dialogStart : dialogStart+dialogEnd]

	for _, want := range []string{
		`class="dialog"`,
		`class="dialog-card"`,
		`class="dialog-head"`,
		`class="dialog-title"`,
		`class="dialog-subtitle"`,
		`class="dialog-title">` + testCatalogT(t, "platform_admin_new_org_title") + `</h3>`,
		testCatalogT(t, "platform_admin_new_org_subtitle"),
		`class="btn btn-ghost btn-icon dialog-close"`,
		testCatalogT(t, "platform_admin_create_organization"),
	} {
		if !strings.Contains(dialog, want) {
			t.Fatalf("expected %q in create-org dialog markup, got:\n%s", want, dialog)
		}
	}

	headIdx := strings.Index(dialog, `class="dialog-head"`)
	cardIdx := strings.Index(dialog, `class="dialog-card"`)
	if cardIdx == -1 || headIdx == -1 || !(cardIdx < headIdx) {
		t.Fatalf("expected dialog-card before dialog-head")
	}
}

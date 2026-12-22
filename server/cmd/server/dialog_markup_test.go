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

func TestStreamPreviewDialogMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := HomeView{
		PageBase: PageBase{
			WorkflowKey:  "org-pv-recovery",
			WorkflowPath: "/my/streams/org-pv-recovery",
			WorkflowName: "Org stream",
		},
		PreviewIframeSrc: "/app/pv-recovery/preview",
	}
	if err := tmpl.ExecuteTemplate(&out, "home_body", view); err != nil {
		t.Fatalf("render home_body: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`id="stream-preview-dialog"`,
		`class="dialog-card"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in stream preview dialog markup, got:\n%s", want, body)
		}
	}

	previewStart := strings.Index(body, `stream-preview-body`)
	if previewStart == -1 {
		t.Fatalf("expected stream-preview-body, got:\n%s", body)
	}
	// Nested loading empty-state + iframe; take through the iframe close tag.
	previewSlice := body[previewStart:]
	iframeEnd := strings.Index(previewSlice, `</iframe>`)
	if iframeEnd == -1 {
		t.Fatalf("expected iframe in org preview body, got:\n%s", previewSlice)
	}
	previewBody := previewSlice[:iframeEnd+len(`</iframe>`)]
	for _, want := range []string{
		`stream-preview-body--iframe`,
		`data-preview-state="loading"`,
		`data-stream-preview-loading`,
		`stream-preview-loading`,
		testCatalogT(t, "stream_chrome_preview_loading"),
		`<iframe`,
		`data-stream-preview-iframe`,
		`src="/app/pv-recovery/preview"`,
		`title="` + testCatalogT(t, "stream_chrome_preview_title", "name", "Org stream") + `"`,
	} {
		if !strings.Contains(previewBody, want) {
			t.Fatalf("expected %q in org preview body, got:\n%s", want, previewBody)
		}
	}
}

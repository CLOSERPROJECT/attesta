package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestStreamPageNewInstanceDialogMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := HomeView{
		PageBase: PageBase{
			WorkflowKey:  "workflow",
			WorkflowPath: "/my/streams/workflow",
			WorkflowName: "Demo workflow",
		},
		StatusFilter:  "all",
		Sort:          "time_desc",
		FilterOptions: testHomeFilterOptions(),
		ProcessGroups: testHomeActiveProcessGroups(nil, "all", "time_desc", 1),
		ShowPreview:   true,
		Start: &StartStreamInstanceView{
			DialogID:    "new-instance-dialog",
			StartAction: "/my/streams/workflow/instance/start",
			ReturnPath:  "/my/streams/workflow/",
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "home_body", view); err != nil {
		t.Fatalf("render home_body: %v", err)
	}
	body := out.String()

	dialogStart := strings.Index(body, `id="new-instance-dialog"`)
	if dialogStart == -1 {
		t.Fatalf("expected new-instance dialog, got:\n%s", body)
	}
	dialogEnd := strings.Index(body[dialogStart:], `</dialog>`)
	if dialogEnd == -1 {
		t.Fatal("expected closing dialog tag for new-instance dialog")
	}
	dialog := body[dialogStart : dialogStart+dialogEnd]

	for _, want := range []string{
		`class="dialog"`,
		`class="dialog-card"`,
		`class="dialog-head"`,
		`class="dialog-title"`,
		`class="dialog-subtitle"`,
		`class="dialog-actions"`,
		`class="dialog-title">` + testCatalogT(t, "stream_chrome_new_instance_title") + `</h3>`,
		testCatalogT(t, "stream_chrome_new_instance_subtitle"),
		`class="btn btn-ghost btn-icon dialog-close"`,
	} {
		if !strings.Contains(dialog, want) {
			t.Fatalf("expected %q in new-instance dialog markup, got:\n%s", want, dialog)
		}
	}

	headIdx := strings.Index(dialog, `class="dialog-head"`)
	titleIdx := strings.Index(dialog, `class="dialog-title"`)
	actionsIdx := strings.Index(dialog, `class="dialog-actions"`)
	if headIdx == -1 || titleIdx == -1 || actionsIdx == -1 {
		t.Fatal("expected dialog-head, title, and actions in new-instance dialog")
	}
	if !(headIdx < titleIdx && titleIdx < actionsIdx) {
		t.Fatalf("expected dialog head before title before actions")
	}
}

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

func TestProcessTerminateDialogMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := ProcessPageView{
		PageBase: PageBase{
			WorkflowKey:  "workflow",
			WorkflowPath: "/my/streams/workflow",
		},
		ProcessID: "process-1",
		Detail: StreamInstanceDetailView{
			WorkflowKey:      "workflow",
			ProcessID:        "process-1",
			CanTerminate:     true,
			TerminateAction:  "/my/streams/workflow/instance/process-1/terminate",
			TerminateSubstep: "2.1",
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "process_content.html", view); err != nil {
		t.Fatalf("render process_content.html: %v", err)
	}
	body := out.String()

	dialogStart := strings.Index(body, `id="terminate-process-dialog"`)
	if dialogStart == -1 {
		t.Fatalf("expected terminate-process dialog, got:\n%s", body)
	}
	dialogEnd := strings.Index(body[dialogStart:], `</dialog>`)
	if dialogEnd == -1 {
		t.Fatal("expected closing dialog tag for terminate-process dialog")
	}
	dialog := body[dialogStart : dialogStart+dialogEnd]

	for _, want := range []string{
		`class="dialog"`,
		`class="dialog-card"`,
		`class="dialog-head"`,
		`class="dialog-title u-text-danger"`,
		`class="dialog-subtitle"`,
		`class="dialog-actions"`,
		testCatalogT(t, "stream_chrome_end_stream_danger_title"),
		testCatalogT(t, "stream_chrome_end_stream_substep", "substep", "2.1"),
		"2.1",
		`action="/my/streams/workflow/instance/process-1/terminate"`,
	} {
		if !strings.Contains(dialog, want) {
			t.Fatalf("expected %q in terminate-process dialog markup, got:\n%s", want, dialog)
		}
	}

	headIdx := strings.Index(dialog, `class="dialog-head"`)
	dangerIdx := strings.Index(dialog, `class="dialog-title u-text-danger"`)
	actionsIdx := strings.Index(dialog, `class="dialog-actions"`)
	if headIdx == -1 || dangerIdx == -1 || actionsIdx == -1 {
		t.Fatal("expected dialog-head, danger title, and actions in terminate dialog")
	}
	if !(headIdx < dangerIdx && dangerIdx < actionsIdx) {
		t.Fatalf("expected dialog head before danger title before actions")
	}
}

func TestStreamPreviewDialogPageScopedMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := HomeView{
		PageBase: PageBase{
			WorkflowKey:  "workflow",
			WorkflowPath: "/my/streams/workflow",
			WorkflowName: "Demo workflow",
		},
		StatusFilter:  "all",
		Sort:          "time_desc",
		FilterOptions: testHomeFilterOptions(),
		ProcessGroups: testHomeActiveProcessGroups(nil, "all", "time_desc", 1),
		ShowPreview:   true,
	}
	if err := tmpl.ExecuteTemplate(&out, "home_body", view); err != nil {
		t.Fatalf("render home_body: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`id="stream-preview-dialog"`,
		`class="dialog"`,
		`class="dialog-card"`,
		`class="stream-preview-body"`,
		testCatalogT(t, "stream_chrome_preview_title", "name", "Demo workflow"),
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in stream preview dialog markup, got excerpt:\n%s", want, body)
		}
	}
	if strings.Contains(body, `stream-preview-dialog-card`) {
		t.Fatal("expected stream preview card sizing class removed from markup")
	}
	if strings.Contains(body, "<iframe") {
		t.Fatalf("Formata preview must use stream_timeline, not iframe, got:\n%s", body)
	}
}

func TestStreamPreviewDialogOrgIframeMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := HomeView{
		PageBase: PageBase{
			WorkflowKey:  "org-pv-recovery",
			WorkflowPath: "/my/streams/org-pv-recovery",
			WorkflowName: "Org stream",
		},
		StatusFilter:      "all",
		Sort:              "time_desc",
		FilterOptions:     testHomeFilterOptions(),
		ProcessGroups:     testHomeActiveProcessGroups(nil, "all", "time_desc", 1),
		ShowPreview:       true,
		PreviewIframeSrc:  "/app/pv-recovery/preview",
	}
	if err := tmpl.ExecuteTemplate(&out, "home_body", view); err != nil {
		t.Fatalf("render home_body: %v", err)
	}
	body := out.String()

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
	if strings.Contains(previewBody, `stream-timeline`) || strings.Contains(previewBody, `class="timeline"`) {
		t.Fatalf("org preview must not embed stream_timeline HTML, got:\n%s", previewBody)
	}
}

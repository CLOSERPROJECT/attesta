package main

import (
	"bytes"
	"strings"
	"testing"
)

func testStreamTimelineView() StreamTimelineView {
	return StreamTimelineView{
		Timeline: []TimelineStep{{
			Summary: StepSummaryView{
				StepID:           "1",
				Title:            "Production",
				OrganizationName: "Acme Org",
				OrgLogoURL:       "https://example.com/logo.png",
				SubstepCount:     1,
			},
			Expanded: true,
			Substeps: []TimelineSubstep{{
				SubstepID: "1.1",
				Title:     "Capture batch data",
				Status:    "available",
				Selected:  true,
				Palette:   "blue",
				Body: &SubstepBodyView{
					WorkflowKey: "workflow",
					ProcessID:   "process-1",
					SubstepID:   "1.1",
					Title:       "Capture batch data",
					Status:      "available",
					Palette:     "blue",
					FormSchema:  `{"type":"object"}`,
				},
			}},
		}},
	}
}

func TestStreamTimelineTemplateRendersStepsAndSubsteps(t *testing.T) {
	tmpl := parseTestTemplates(t)
	cat := loadTestCatalogs(t)[defaultLocale]

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "stream_timeline", testStreamTimelineView()); err != nil {
		t.Fatalf("render stream_timeline template: %v", err)
	}
	body := out.String()
	compactBody := strings.Join(strings.Fields(body), " ")

	for _, want := range []string{
		`class="stream-timeline-list"`,
		`class="stream-timeline-step"`,
		`class="stream-timeline-step-summary"`,
		`class="stream-step-summary-org-mark"`,
		`src="https://example.com/logo.png"`,
		`class="tip"`,
		`data-tooltip="` + testCatalogT(t, "stream_chrome_tip_organization") + `"`,
		`class="stream-timeline-substeps"`,
		`class="substep substep-available"`,
		`class="substep-accordion js-process-substep-panel"`,
		`data-substep-id="1.1"`,
		`class="substep-details"`,
		`class="stream-step-summary-meta"`,
		`<span class="status" aria-label="` + cat.T("stream_chrome_status_aria", "status", cat.StreamTimelineStatus("available")) + `">` + cat.StreamTimelineStatus("available") + `</span>`,
		"Production",
		"Acme Org",
		`data-tooltip="` + testCatalogT(t, "stream_chrome_tip_steps") + `"`,
		"Capture batch data",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered timeline, got: %s", want, body)
		}
	}
	if !strings.Contains(compactBody, `class="substep-accordion js-process-substep-panel" data-substep-id="1.1" aria-labelledby="substep-1-1-heading" open`) {
		t.Fatalf("expected selected substep accordion open, got: %s", body)
	}
}

func TestStreamTimelineTemplateHidesStatusWhenHideStatus(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := testStreamTimelineView()
	view.HideStatus = true

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "stream_timeline", view); err != nil {
		t.Fatalf("render stream_timeline template: %v", err)
	}
	body := out.String()

	if strings.Contains(body, `<span class="status">`) {
		t.Fatalf("did not expect status pill when HideStatus is true, got: %s", body)
	}
	if strings.Contains(body, `class="substep substep-available"`) {
		t.Fatalf("did not expect status-colored substep class when HideStatus is true, got: %s", body)
	}
	if !strings.Contains(body, `class="substep"`) {
		t.Fatalf("expected bare substep class, got: %s", body)
	}
}

func TestStreamTimelineTemplateRendersOrgLogoFallback(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := testStreamTimelineView()
	view.Timeline[0].Summary.OrgLogoURL = ""

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "stream_timeline", view); err != nil {
		t.Fatalf("render stream_timeline template: %v", err)
	}
	body := out.String()

	if strings.Contains(body, `src="https://example.com/logo.png"`) {
		t.Fatalf("did not expect org logo img when URL empty, got: %s", body)
	}
	if strings.Contains(body, `class="stream-step-summary-org-mark"`) {
		t.Fatalf("did not expect org mark square for building fallback, got: %s", body)
	}
	if !strings.Contains(body, `class="icon-svg"`) {
		t.Fatalf("expected building icon fallback svg, got: %s", body)
	}
}

func TestStreamTimelineTemplateRendersMissingBodyMessage(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := testStreamTimelineView()
	view.Timeline[0].Substeps[0].Body = nil

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "stream_timeline", view); err != nil {
		t.Fatalf("render stream_timeline template: %v", err)
	}
	body := out.String()

	if !strings.Contains(body, testCatalogT(t, "stream_chrome_no_substep_form")) {
		t.Fatalf("expected missing-action fallback copy, got: %s", body)
	}
}

func TestStreamTimelineTemplateRendersDoneSubstepMetaFromBody(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := testStreamTimelineView()
	view.Timeline[0].Substeps[0].Status = "locked"
	view.Timeline[0].Substeps[0].DoneAt = ""
	view.Timeline[0].Substeps[0].DoneBy = ""
	view.Timeline[0].Substeps[0].Body.Status = "done"
	view.Timeline[0].Substeps[0].Body.DoneAt = "2026-03-05 14:30 UTC"
	view.Timeline[0].Substeps[0].Body.DoneAtISO = "2026-03-05T14:30:00Z"
	view.Timeline[0].Substeps[0].Body.DoneBy = "alice@example.com"

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "stream_timeline", view); err != nil {
		t.Fatalf("render stream_timeline template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="substep-meta"`,
		`class="js-local-datetime"`,
		`datetime="2026-03-05T14:30:00Z"`,
		"2026-03-05 14:30 UTC",
		"alice@example.com",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered timeline, got: %s", want, body)
		}
	}
}

func TestStreamTimelineTemplateRendersDoneSubstepMetaClasses(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := testStreamTimelineView()
	view.Timeline[0].Substeps[0].Body = nil
	view.Timeline[0].Substeps[0].Status = "done"
	view.Timeline[0].Substeps[0].DoneAt = "2026-03-05 14:30 UTC"
	view.Timeline[0].Substeps[0].DoneAtISO = "2026-03-05T14:30:00Z"
	view.Timeline[0].Substeps[0].DoneBy = "alice@example.com"

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "stream_timeline", view); err != nil {
		t.Fatalf("render stream_timeline template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="substep-meta"`,
		`class="substep-meta-time"`,
		`class="substep-meta-actor"`,
		`class="tip`,
		`data-tooltip="` + testCatalogT(t, "stream_chrome_tip_completed_at") + `"`,
		`class="js-local-datetime"`,
		`datetime="2026-03-05T14:30:00Z"`,
		"2026-03-05 14:30 UTC",
		`data-tooltip="` + testCatalogT(t, "stream_chrome_tip_operator") + `"`,
		"alice@example.com",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered timeline, got: %s", want, body)
		}
	}
	if strings.Contains(body, `class="time"`) || strings.Contains(body, `class="actor"`) {
		t.Fatalf("expected substep-meta-* classes, not legacy time/actor classes, got: %s", body)
	}
}

func TestStreamTimelineStepSummaryHasAccessibleName(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "stream_timeline", testStreamTimelineView()); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`id="stream-timeline-step-1"`,
		`aria-labelledby="stream-timeline-step-1-summary"`,
		`id="stream-timeline-step-1-summary"`,
		`Production`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in output, got: %s", want, body)
		}
	}
	if strings.Contains(body, `aria-label="Open stream step"`) {
		t.Fatal("generic aria-label should be replaced by aria-labelledby")
	}
}

func TestStreamTimelineTemplateUsesSubstepTitleHeadingClass(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "stream_timeline", testStreamTimelineView()); err != nil {
		t.Fatalf("render stream_timeline template: %v", err)
	}
	body := out.String()

	if !strings.Contains(body, `class="substep-title-heading"`) {
		t.Fatalf("expected substep title heading class, got: %s", body)
	}
	if strings.Contains(body, `class="stream-step-summary-title">Capture batch data`) {
		t.Fatalf("substep title must not reuse stream-step-summary-title, got: %s", body)
	}
}

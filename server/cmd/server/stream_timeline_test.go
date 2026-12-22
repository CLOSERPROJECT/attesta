package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func testStreamTimeline() []TimelineStep {
	return []TimelineStep{{
		Summary: StepSummaryView{
			StepID:       "1",
			Title:        "Production",
			SubstepCount: 1,
		},
		Expanded: true,
		Substeps: []TimelineSubstep{testTimelineSubstep()},
	}}
}

func TestStreamTimelineTemplateRendersStepsAndSubsteps(t *testing.T) {
	tmpl := parseTestTemplates(t)
	cat := loadTestCatalogs(t)[defaultLocale]

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "stream_timeline", testStreamTimeline()); err != nil {
		t.Fatalf("render stream_timeline template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="stream-timeline-list"`,
		`class="stream-timeline-step"`,
		`class="stream-timeline-step-summary"`,
		`class="stream-timeline-substeps"`,
		`class="substep-accordion js-process-substep-panel" data-substep-id="1.1" aria-labelledby="substep-1-1-heading"`,
		`class="substep-details"`,
		`class="stream-step-summary-meta"`,
		`<span class="status" aria-label="` + cat.T("stream_chrome_status_aria", "status", cat.TaskStatus("active")) + `">` + cat.TaskStatus("active") + `</span>`,
		"Production",
		`data-tooltip="` + testCatalogT(t, "stream_chrome_tip_steps") + `"`,
		"Capture batch data",
	} {
		assertContainsHTML(t, body, want)
	}
}

func TestStreamTimelineStepSummaryHasAccessibleName(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "stream_timeline", testStreamTimeline()); err != nil {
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
	if err := tmpl.ExecuteTemplate(&out, "stream_timeline", testStreamTimeline()); err != nil {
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

func TestTimelineStepsFromDTO(t *testing.T) {
	steps := []org.TimelineStepDTO{{
		StepID: "1", Title: "Intake", SubstepCount: 1,
		Substeps: []org.TimelineSubstepDTO{{
			SubstepID: "intake.check", Title: "Check", Status: "todo", BlockedReason: "wait",
			OrgActionable: true, SubmitMany: true, Href: "/app/s/i/T1/intake/T1/check",
			Submissions: []org.TimelineSubmissionDTO{{Timestamp: "2026-11-19T11:00:00Z", TimestampHuman: "19 Nov", UserID: "ops@test"}},
		}},
	}, {
		StepID: "2", Title: "Lots", Expanded: true,
		Rows: []org.TimelineRowDTO{{ID: "L-1", Label: "Lot L-1", Substeps: []org.TimelineSubstepDTO{{SubstepID: "lots.weigh"}}}},
	}}

	got := timelineStepsFromDTO(steps, false)
	sub := got[0].Substeps[0]
	if got[0].Summary != (StepSummaryView{StepID: "1", Title: "Intake", SubstepCount: 1}) ||
		sub.SubstepID != "intake.check" || sub.Title != "Check" || sub.Status != "todo" || sub.BlockedReason != "wait" ||
		!sub.Actionable || !sub.SubmitMany || sub.Href != "/app/s/i/T1/intake/T1/check" ||
		len(sub.Submissions) != 1 || sub.Submissions[0] != (TimelineSubmissionView{Timestamp: "2026-11-19T11:00:00Z", TimestampHuman: "19 Nov", UserID: "ops@test"}) {
		t.Fatalf("once step = %#v", got[0])
	}
	if got[0].Expanded || !got[1].Expanded || got[1].Rows[0].Expanded {
		t.Fatalf("the act-now hint decides what is open: %#v", got)
	}
	if row := got[1].Rows[0]; row.ID != "L-1" || row.Label != "Lot L-1" || row.Substeps[0].SubstepID != "lots.weigh" {
		t.Fatalf("row = %#v", row)
	}

	opened := timelineStepsFromDTO(steps, true)
	if !opened[0].Expanded || !opened[1].Rows[0].Expanded {
		t.Fatalf("openAll must open every nest: %#v", opened)
	}
}

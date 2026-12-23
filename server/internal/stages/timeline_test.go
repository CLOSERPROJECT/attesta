package stages

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func testStreamTimeline() []timelineStep {
	return []timelineStep{{
		Summary: stepSummaryView{
			StepID:       "1",
			Title:        "Production",
			SubstepCount: 1,
		},
		Expanded: true,
		Substeps: []timelineSubstep{testTimelineSubstep()},
	}}
}

func TestStreamTimelineTemplateRendersStepsAndSubsteps(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	cat := stageVisitor(t, "en")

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
		`class="substep-accordion" aria-labelledby="substep-1-1-heading"`,
		`<span class="pill pill-panel">1.1</span>`,
		`class="substep-details"`,
		`class="stream-step-summary-meta"`,
		`<span class="status" aria-label="` + cat.T("stream_chrome_status_aria", "status", cat.Message(taskStatusMessage("active"))) + `">` + cat.Message(taskStatusMessage("active")) + `</span>`,
		"Production",
		`data-tooltip="` + stageText(t, "stream_chrome_tip_steps") + `"`,
		"Capture batch data",
	} {
		assertStageHTML(t, body, want)
	}
}

func TestStreamTimelineStepSummaryHasAccessibleName(t *testing.T) {
	tmpl := stageVisitor(t, "en")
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
	tmpl := stageVisitor(t, "en")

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
			Submissions: []org.TimelineSubmissionDTO{{Timestamp: "2026-11-19T11:00:00Z", TimestampHuman: "19 Nov", UserID: "ops@test", Role: "lab", RoleName: "Laboratory"}},
		}},
	}, {
		StepID: "2", Title: "Lots", Expanded: true,
		Rows: []org.TimelineRowDTO{{ID: "L-1", Label: "Lot L-1", Substeps: []org.TimelineSubstepDTO{{SubstepID: "lots.weigh"}}}},
	}}

	got := timelineStepsFromDTO(steps, org.StreamInstanceActive)
	sub := got[0].Substeps[0]
	if got[0].Summary != (stepSummaryView{StepID: "1", Title: "Intake", SubstepCount: 1}) ||
		sub.SubstepID != "intake.check" || sub.Title != "Check" || sub.Status != "todo" || sub.BlockedReason != "wait" ||
		len(sub.Submissions) != 1 || sub.Submissions[0] != (timelineSubmissionView{Timestamp: "2026-11-19T11:00:00Z", TimestampHuman: "19 Nov", UserID: "ops@test", RoleName: "Laboratory"}) {
		t.Fatalf("once step = %#v", got[0])
	}
	if got[0].Expanded || !got[1].Expanded || got[1].Rows[0].Expanded {
		t.Fatalf("the act-now hint decides what is open: %#v", got)
	}
	if row := got[1].Rows[0]; row.ID != "L-1" || row.Label != "Lot L-1" || row.Substeps[0].SubstepID != "lots.weigh" {
		t.Fatalf("row = %#v", row)
	}

	opened := timelineStepsFromDTO(steps, org.StreamInstanceDone)
	if !opened[0].Expanded || !opened[1].Rows[0].Expanded {
		t.Fatalf("openAll must open every nest: %#v", opened)
	}
}

func TestStreamTimelineTemplateRendersEachRows(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	view := []timelineStep{{
		Summary: stepSummaryView{
			StepID:       "2",
			Title:        "Lavorazione ×2",
			SubstepCount: 2,
		},
		Expanded: true,
		Rows: []timelineRowGroup{{
			ID: "L-wait", Label: "Lotto L-wait", Expanded: true,
			Substeps: []timelineSubstep{{
				SubstepID:     "lot_processing/startLot",
				Title:         "Apri lotto",
				Status:        "upcoming",
				BlockedReason: "Linea occupata: lotto L-open",
			}},
		}},
	}}
	var out strings.Builder
	if err := tmpl.ExecuteTemplate(&out, "stream_timeline", view); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	for _, want := range []string{
		`class="stream-timeline-rows"`,
		`class="stream-timeline-row"`,
		"Lavorazione ×2",
		"Lotto L-wait",
		"Linea occupata: lotto L-open",
		`class="substep"`,
		`data-task-status="upcoming"`,
		`class="substep-accordion"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in:\n%s", want, body)
		}
	}
}

func TestSubstepShellRendersDoneAccordionWithOpenSubmissions(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	view := timelineSubstep{
		SubstepID: "intake.arrive",
		Title:     "Arrive",
		Status:    "done",
		Submissions: []timelineSubmissionView{
			{Timestamp: "2026-11-19T10:00:00Z", TimestampHuman: "2026-11-19 10:00 UTC", UserID: "ops@test", RoleName: "Operator"},
		},
	}
	var out strings.Builder
	if err := tmpl.ExecuteTemplate(&out, "substep_shell", view); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	compact := strings.Join(strings.Fields(body), " ")
	for _, want := range []string{
		`class="substep-accordion"`,
		`class="substep-org-submissions" open`,
		stageText(t, "stream_chrome_submissions_summary", "count", 1),
		"ops@test, Operator",
	} {
		if !strings.Contains(compact, want) && !strings.Contains(body, want) {
			t.Fatalf("expected %q in:\n%s", want, body)
		}
	}
}

func TestSubstepShellOmitsEmptySubmissionsShell(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	view := timelineSubstep{
		SubstepID: "intake.check",
		Title:     "Check",
		Status:    "todo",
	}
	var out strings.Builder
	if err := tmpl.ExecuteTemplate(&out, "substep_shell", view); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	if strings.Contains(body, "substep-org-submissions") || strings.Contains(body, "Submissions (") {
		t.Fatalf("empty submissions must omit shell, got:\n%s", body)
	}
}

func TestSubstepShellOrgTaskStatusHookAndLabel(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	cat := stageVisitor(t, "en")
	for status, want := range map[string]string{
		"todo":     "To do",
		"active":   "Active",
		"upcoming": "Upcoming",
		"idle":     "Idle",
		"done":     "Done",
	} {
		view := timelineSubstep{
			SubstepID: "intake.check",
			Title:     "Check",
			Status:    status,
		}
		var out strings.Builder
		if err := tmpl.ExecuteTemplate(&out, "substep_shell", view); err != nil {
			t.Fatal(err)
		}
		body := out.String()
		if got := cat.Message(taskStatusMessage(status)); got != want {
			t.Fatalf("TaskStatus(%s) = %q, want %q", status, got, want)
		}
		for _, wantFrag := range []string{
			`class="substep"`,
			`data-task-status="` + status + `"`,
			`">` + want + `</span>`,
		} {
			if !strings.Contains(body, wantFrag) {
				t.Fatalf("%s: expected %q in:\n%s", status, wantFrag, body)
			}
		}
	}
}

func testTimelineSubstep() timelineSubstep {
	return timelineSubstep{
		SubstepID: "1.1",
		Title:     "Capture batch data",
		Status:    "active",
	}
}

func TestSubstepShellTemplateRendersAccordion(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	cat := stageVisitor(t, "en")

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "substep_shell", testTimelineSubstep()); err != nil {
		t.Fatalf("render substep_shell template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="substep" data-task-status="active"`,
		`class="substep-details"`,
		`<span class="status" aria-label="` + cat.T("stream_chrome_status_aria", "status", cat.Message(taskStatusMessage("active"))) + `">` + cat.Message(taskStatusMessage("active")) + `</span>`,
		"Capture batch data",
		`class="substep-accordion" aria-labelledby="substep-1-1-heading">`,
		`<span class="pill pill-panel">1.1</span>`,
	} {
		assertStageHTML(t, body, want)
	}
}

func TestSubstepShellTemplateAccessibleAccordionName(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "substep_shell", testTimelineSubstep()); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`id="substep-1-1-heading"`,
		`aria-labelledby="substep-1-1-heading"`,
		`Capture batch data`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q, got: %s", want, body)
		}
	}
}

func TestSubstepShellSummaryIsFocusable(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "substep_shell", testTimelineSubstep()); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	if !strings.Contains(body, `class="substep-accordion-summary"`) {
		t.Fatalf("expected substep summary, got: %s", body)
	}
	if strings.Contains(body, `tabindex="-1"`) {
		t.Fatalf("substep summary must stay in tab order; got tabindex=-1: %s", body)
	}
}

func TestSubstepShellStatusHasAccessibleLabel(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	cat := stageVisitor(t, "en")
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "substep_shell", testTimelineSubstep()); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	if !strings.Contains(body, `aria-label="`+cat.T("stream_chrome_status_aria", "status", cat.Message(taskStatusMessage("active")))+`"`) {
		t.Fatalf("expected status aria-label, got: %s", body)
	}
}

func TestSubstepShellTemplateSaysWhenThereIsNothingToShow(t *testing.T) {
	tmpl := stageVisitor(t, "en")

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "substep_shell", testTimelineSubstep()); err != nil {
		t.Fatalf("render substep_shell template: %v", err)
	}
	body := out.String()

	if !strings.Contains(body, stageText(t, "stream_chrome_no_substep_form")) {
		t.Fatalf("expected the empty substep copy, got: %s", body)
	}
}

func TestStepSummaryTemplateRendersSubstepCount(t *testing.T) {
	tmpl := stageVisitor(t, "en")

	var out bytes.Buffer
	summary := stepSummaryView{StepID: "1", Title: "Production", SubstepCount: 3}
	if err := tmpl.ExecuteTemplate(&out, "stream_step_summary", summary); err != nil {
		t.Fatalf("render stream_step_summary template: %v", err)
	}
	body := out.String()
	compactBody := strings.Join(strings.Fields(body), " ")

	for _, want := range []string{
		`class="stream-step-summary-main"`,
		`class="stream-step-summary-title"`,
		`class="stream-step-summary-meta"`,
		`stream-step-summary-meta-icon`,
		`data-tooltip="` + stageText(t, "stream_chrome_tip_steps") + `"`,
		`aria-label="` + stageText(t, "stream_chrome_tip_steps") + `"`,
		"Production",
		`</span> 3 </span>`,
	} {
		if !strings.Contains(compactBody, want) {
			t.Fatalf("expected %q in rendered step summary, got: %s", want, body)
		}
	}
}

func TestStepSummaryTemplateOmitsMetaWithoutSubsteps(t *testing.T) {
	tmpl := stageVisitor(t, "en")

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "stream_step_summary", stepSummaryView{StepID: "2", Title: "Review"}); err != nil {
		t.Fatalf("render stream_step_summary template: %v", err)
	}
	if body := out.String(); strings.Contains(body, "stream-step-summary-meta") || !strings.Contains(body, "Review") {
		t.Fatalf("expected the title alone, got: %s", body)
	}
}

package main

import (
	"strings"
	"testing"
)

func TestStreamTimelineTemplateRendersEachRows(t *testing.T) {
	tmpl := parseTestTemplates(t)
	view := []TimelineStep{{
		Summary: StepSummaryView{
			StepID:       "2",
			Title:        "Lavorazione ×2",
			SubstepCount: 2,
		},
		Expanded: true,
		Rows: []TimelineRowGroup{{
			ID: "L-wait", Label: "Lotto L-wait", Expanded: true,
			Substeps: []TimelineSubstep{{
				SubstepID:     "lot_processing/startLot",
				Title:         "Apri lotto",
				Status:        "upcoming",
				BlockedReason: "Linea occupata: lotto L-open",
				Href:          "/app/pv-recovery/i/T1/lot_processing/new/startLot?seed.lotId=L-wait",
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
		`class="substep-accordion js-process-substep-panel"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in:\n%s", want, body)
		}
	}
	if strings.Contains(body, `class="substep-card-link"`) {
		t.Fatalf("upcoming non-actionable must stay accordion, got:\n%s", body)
	}
}

func TestSubstepShellRendersOrgActionableCardLink(t *testing.T) {
	tmpl := parseTestTemplates(t)
	view := TimelineSubstep{
		SubstepID:  "intake.check",
		Title:      "Check",
		Status:     "todo",
		Actionable: true,
		SubmitMany: true,
		Href:       "/app/pv-recovery/i/T1/intake/T1/check",
		Submissions: []TimelineSubmissionView{
			{Timestamp: "2026-11-19T11:00:00Z", TimestampHuman: "2026-11-19 11:00 UTC", UserID: "ops@test"},
			{Timestamp: "2026-11-19T12:00:00Z", TimestampHuman: "2026-11-19 12:00 UTC", UserID: "ops@test"},
		},
	}
	var out strings.Builder
	if err := tmpl.ExecuteTemplate(&out, "substep_shell", view); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	for _, want := range []string{
		`data-org-actionable="true"`,
		`class="substep-card-link"`,
		`href="/app/pv-recovery/i/T1/intake/T1/check"`,
		testCatalogT(t, "stream_chrome_submissions_summary", "count", 2),
		`datetime="2026-11-19T11:00:00Z"`,
		"ops@test",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in:\n%s", want, body)
		}
	}
	if strings.Contains(body, "Open in /app") {
		t.Fatalf("todo card must not render Open in /app, got:\n%s", body)
	}
	if strings.Contains(body, `class="substep-accordion`) {
		t.Fatalf("many+todo must use card link, not accordion, got:\n%s", body)
	}
	cardIdx := strings.Index(body, `class="substep-card-link"`)
	subsIdx := strings.Index(body, `class="substep-org-submissions"`)
	if cardIdx < 0 || subsIdx < 0 || subsIdx < cardIdx {
		t.Fatalf("submissions row must follow card link under li, got:\n%s", body)
	}
}

func TestSubstepShellRendersDoneAccordionWithOpenSubmissions(t *testing.T) {
	tmpl := parseTestTemplates(t)
	view := TimelineSubstep{
		SubstepID: "intake.arrive",
		Title:     "Arrive",
		Status:    "done",
		Href:      "/app/pv-recovery/i/T1/intake/T1/arrive",
		Submissions: []TimelineSubmissionView{
			{Timestamp: "2026-11-19T10:00:00Z", TimestampHuman: "2026-11-19 10:00 UTC", UserID: "ops@test"},
		},
	}
	var out strings.Builder
	if err := tmpl.ExecuteTemplate(&out, "substep_shell", view); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	compact := strings.Join(strings.Fields(body), " ")
	for _, want := range []string{
		`class="substep-accordion js-process-substep-panel"`,
		`class="substep-org-submissions" open`,
		testCatalogT(t, "stream_chrome_submissions_summary", "count", 1),
	} {
		if !strings.Contains(compact, want) && !strings.Contains(body, want) {
			t.Fatalf("expected %q in:\n%s", want, body)
		}
	}
	if strings.Contains(body, `class="substep-card-link"`) || strings.Contains(body, "Open in /app") {
		t.Fatalf("done must accordion without Open in /app, got:\n%s", body)
	}
}

func TestSubstepShellOmitsEmptySubmissionsShell(t *testing.T) {
	tmpl := parseTestTemplates(t)
	view := TimelineSubstep{
		SubstepID:  "intake.check",
		Title:      "Check",
		Status:     "todo",
		Actionable: true,
		Href:       "/app/pv-recovery/i/T1/intake/T1/check",
	}
	var out strings.Builder
	if err := tmpl.ExecuteTemplate(&out, "substep_shell", view); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	if strings.Contains(body, "substep-org-submissions") || strings.Contains(body, "Submissions (") {
		t.Fatalf("empty submissions must omit shell, got:\n%s", body)
	}
	if !strings.Contains(body, `class="substep-card-link"`) {
		t.Fatalf("once-todo must still be card link, got:\n%s", body)
	}
	if strings.Contains(body, "Open in /app") {
		t.Fatalf("must not render Open in /app, got:\n%s", body)
	}
}

func TestSubstepShellOmitsDataOrgActionableWhenNotActionable(t *testing.T) {
	tmpl := parseTestTemplates(t)
	view := TimelineSubstep{
		SubstepID: "intake.check",
		Title:     "Check",
		Status:    "active",
		Href:      "/app/pv-recovery/i/T1/intake/T1/check",
	}
	var out strings.Builder
	if err := tmpl.ExecuteTemplate(&out, "substep_shell", view); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	if strings.Contains(body, `data-org-actionable="true"`) {
		t.Fatalf("non-actionable must omit data-org-actionable, got:\n%s", body)
	}
}

func TestSubstepShellOrgTaskStatusHookAndLabel(t *testing.T) {
	tmpl := parseTestTemplates(t)
	cat := loadTestCatalogs(t)[defaultLocale]
	for status, want := range map[string]string{
		"todo":     "To do",
		"active":   "Active",
		"upcoming": "Upcoming",
		"idle":     "Idle",
		"done":     "Done",
	} {
		view := TimelineSubstep{
			SubstepID: "intake.check",
			Title:     "Check",
			Status:    status,
		}
		var out strings.Builder
		if err := tmpl.ExecuteTemplate(&out, "substep_shell", view); err != nil {
			t.Fatal(err)
		}
		body := out.String()
		if got := cat.TaskStatus(status); got != want {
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

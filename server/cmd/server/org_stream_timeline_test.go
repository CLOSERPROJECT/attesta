package main

import (
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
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
	tmpl := parseTestTemplates(t)
	view := TimelineSubstep{
		SubstepID: "intake.arrive",
		Title:     "Arrive",
		Status:    "done",
		Submissions: []TimelineSubmissionView{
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
		testCatalogT(t, "stream_chrome_submissions_summary", "count", 1),
		"ops@test, Operator",
	} {
		if !strings.Contains(compact, want) && !strings.Contains(body, want) {
			t.Fatalf("expected %q in:\n%s", want, body)
		}
	}
}

func TestSubstepShellOmitsEmptySubmissionsShell(t *testing.T) {
	tmpl := parseTestTemplates(t)
	view := TimelineSubstep{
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
	tmpl := parseTestTemplates(t)
	cat := loadTestCatalogs(t)[page.DefaultLocale]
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

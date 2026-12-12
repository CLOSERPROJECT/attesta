package main

import (
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func TestOrgJobSeedFieldFromInstanceID(t *testing.T) {
	if got := orgJobSeedField(org.Job{InstanceID: "$.lotId"}); got != "lotId" {
		t.Fatalf("got %q", got)
	}
	if got := orgJobSeedField(org.Job{InstanceID: "$lookup($domain.lot, $.id)"}); got != "" {
		t.Fatalf("complex expr must not seed, got %q", got)
	}
}

func TestAppOrgSeededStartTaskPath(t *testing.T) {
	got := appOrgSeededStartTaskPath("pv-recovery", "T1", "lot_processing", "startLot", "lotId", "L-wait")
	want := "/app/pv-recovery/i/T1/lot_processing/new/startLot?seed.lotId=L-wait"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestBuildOrgTimelineStepsEachGroupAndSeed(t *testing.T) {
	cfg := org.OrgConfig{
		Jobs: org.OrderedObject{
			Keys: []string{"intake", "lot_processing"},
			Values: map[string]any{
				"intake": org.Job{
					Title: "Ingresso",
					Tasks: []org.TaskConfig{
						{"id": "arrive", "title": "Arrive"},
						{"id": "check", "title": "Check", "submit": "many"},
					},
				},
				"lot_processing": org.Job{
					Title:      "Lavorazione",
					InstanceID: "$.lotId",
					Tasks: []org.TaskConfig{
						{"id": "startLot", "title": "Apri lotto"},
						{"id": "weigh", "title": "Pesa", "submit": "many"},
					},
				},
			},
		},
	}
	domain := org.EmptyDomain()
	domain.JobInstances = []org.JobInstance{
		{JobID: "intake", ID: "T1", Label: "T1"},
		{JobID: "lot_processing", ID: "L-open", Label: "Lotto L-open"},
	}
	domain.Submissions = []org.Submission{
		{JobID: "intake", TaskID: "arrive", JobInstanceID: "T1", Timestamp: "2026-11-19T10:00:00Z", UserID: "ops@test"},
		{JobID: "intake", TaskID: "check", JobInstanceID: "T1", Timestamp: "2026-11-19T11:00:00Z", UserID: "ops@test"},
		{JobID: "intake", TaskID: "check", JobInstanceID: "T1", Timestamp: "2026-11-19T12:00:00Z", UserID: "ops@test"},
		{JobID: "lot_processing", TaskID: "startLot", JobInstanceID: "L-open", Timestamp: "2026-11-19T12:30:00Z", UserID: "line@test"},
	}
	timeline := org.StreamTimeline{Steps: []org.StreamTimelineStep{
		{
			JobID: "intake", Title: "Ingresso",
			Tasks: []org.StreamTimelineTask{
				{ID: "arrive", Title: "Arrive", State: org.TaskStatusDone},
				{ID: "check", Title: "Check", State: org.TaskStatusTodo},
			},
		},
		{
			JobID: "lot_processing", Title: "Lavorazione",
			Rows: []org.StreamTimelineRow{
				{
					ID: "L-open", Label: "Lotto L-open",
					Tasks: []org.StreamTimelineTask{
						{ID: "startLot", Title: "Apri lotto", State: org.TaskStatusDone},
						{ID: "weigh", Title: "Pesa", State: org.TaskStatusTodo},
					},
				},
				{
					ID: "L-wait", Label: "Lotto L-wait",
					Tasks: []org.StreamTimelineTask{
						{
							ID: "startLot", Title: "Apri lotto", State: org.TaskStatusTodo,
							BlockedReason: "",
						},
						{ID: "weigh", Title: "Pesa", State: org.TaskStatusUpcoming},
					},
				},
			},
		},
	}}

	steps := buildOrgTimelineSteps(cfg, domain, timeline, "pv-recovery", "T1")
	if len(steps) != 2 {
		t.Fatalf("steps = %#v", steps)
	}
	if steps[0].Summary.Title != "Ingresso" || len(steps[0].Substeps) != 2 || len(steps[0].Rows) != 0 {
		t.Fatalf("once step = %#v", steps[0])
	}
	if steps[0].Substeps[0].Href != "/app/pv-recovery/i/T1/intake/T1/arrive" {
		t.Fatalf("once href = %q", steps[0].Substeps[0].Href)
	}
	if steps[0].Substeps[0].OrgActionable || !steps[0].Substeps[1].OrgActionable {
		t.Fatalf("org actionable flags = done=%v todo=%v", steps[0].Substeps[0].OrgActionable, steps[0].Substeps[1].OrgActionable)
	}
	if !steps[0].Substeps[0].OrgTask || !steps[1].Rows[0].Substeps[1].OrgTask {
		t.Fatalf("Org-backed substeps must carry OrgTask, got %#v", steps[0].Substeps[0])
	}
	if steps[0].Substeps[0].SubmitMany || !steps[0].Substeps[1].SubmitMany {
		t.Fatalf("submitMany flags = arrive=%v check=%v", steps[0].Substeps[0].SubmitMany, steps[0].Substeps[1].SubmitMany)
	}
	if len(steps[0].Substeps[0].Submissions) != 1 {
		t.Fatalf("once submissions = %#v", steps[0].Substeps[0].Submissions)
	}
	if len(steps[0].Substeps[1].Submissions) != 2 {
		t.Fatalf("many submissions = %#v", steps[0].Substeps[1].Submissions)
	}
	if steps[0].Substeps[1].Submissions[0].Timestamp != "2026-11-19T11:00:00Z" {
		t.Fatalf("many must be oldest-first, got %#v", steps[0].Substeps[1].Submissions)
	}
	if steps[1].Summary.Title != "Lavorazione ×2" || len(steps[1].Rows) != 2 {
		t.Fatalf("each step = %#v", steps[1])
	}
	open := steps[1].Rows[0]
	if open.Substeps[0].Href != "/app/pv-recovery/i/T1/lot_processing/L-open/startLot" {
		t.Fatalf("open href = %q", open.Substeps[0].Href)
	}
	if len(open.Substeps[0].Submissions) != 1 || open.Substeps[0].OrgActionable {
		t.Fatalf("open startLot submissions/actionable = %#v", open.Substeps[0])
	}
	if !open.Substeps[1].OrgActionable || !open.Substeps[1].SubmitMany || len(open.Substeps[1].Submissions) != 0 {
		t.Fatalf("weigh actionable/submitMany/empty submissions = %#v", open.Substeps[1])
	}
	wait := steps[1].Rows[1]
	wantSeed := "/app/pv-recovery/i/T1/lot_processing/new/startLot?seed.lotId=L-wait"
	if wait.Substeps[0].Href != wantSeed {
		t.Fatalf("seed href = %q, want %q", wait.Substeps[0].Href, wantSeed)
	}
	if !wait.Substeps[0].OrgActionable {
		t.Fatalf("provisional can-start must be org-actionable")
	}
	if len(wait.Substeps[0].Submissions) != 0 {
		t.Fatalf("provisional must not attach submissions, got %#v", wait.Substeps[0].Submissions)
	}
	wantWeigh := "/app/pv-recovery/i/T1/lot_processing/new/weigh?seed.lotId=L-wait"
	if wait.Substeps[1].Href != wantWeigh {
		t.Fatalf("provisional non-start href = %q, want %q", wait.Substeps[1].Href, wantWeigh)
	}
}

func TestOrgTimelineSubmissionsSkipsEmpty(t *testing.T) {
	if got := orgTimelineSubmissions(org.EmptyDomain(), "intake", "T1", "arrive"); got != nil {
		t.Fatalf("empty = %#v", got)
	}
}

func TestStreamTimelineTemplateRendersEachRows(t *testing.T) {
	tmpl := parseTestTemplates(t)
	view := StreamTimelineView{
		Timeline: []TimelineStep{{
			Summary: StepSummaryView{
				StepID:       "2",
				Title:        "Lavorazione ×2",
				HideOrgMark:  true,
				SubstepCount: 2,
			},
			Expanded: true,
			Rows: []TimelineRowGroup{{
				ID: "L-wait", Label: "Lotto L-wait", Expanded: true,
				Substeps: []TimelineSubstep{{
					SubstepID:     "lot_processing/startLot",
					Title:         "Apri lotto",
					Status:        "upcoming",
					OrgTask:       true,
					BlockedReason: "Linea occupata: lotto L-open",
					Href:          "/app/pv-recovery/i/T1/lot_processing/new/startLot?seed.lotId=L-wait",
				}},
			}},
		}},
	}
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
	if strings.Contains(body, "Open in /app") {
		t.Fatalf("upcoming Org card must not render Open in /app, got:\n%s", body)
	}
	if strings.Contains(body, `class="substep-card-link"`) {
		t.Fatalf("upcoming non-actionable must stay accordion, got:\n%s", body)
	}
}

func TestSubstepShellRendersOrgActionableCardLink(t *testing.T) {
	tmpl := parseTestTemplates(t)
	view := StreamTimelineSubstepView{
		Substep: TimelineSubstep{
			SubstepID:     "intake.check",
			Title:         "Check",
			Status:        "todo",
			OrgTask:       true,
			OrgActionable: true,
			SubmitMany:    true,
			Href:          "/app/pv-recovery/i/T1/intake/T1/check",
			Submissions: []TimelineSubmissionView{
				{Timestamp: "2026-11-19T11:00:00Z", TimestampHuman: "2026-11-19 11:00 UTC", UserID: "ops@test"},
				{Timestamp: "2026-11-19T12:00:00Z", TimestampHuman: "2026-11-19 12:00 UTC", UserID: "ops@test"},
			},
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
	view := StreamTimelineSubstepView{
		Substep: TimelineSubstep{
			SubstepID: "intake.arrive",
			Title:     "Arrive",
			Status:    "done",
			OrgTask:   true,
			Href:      "/app/pv-recovery/i/T1/intake/T1/arrive",
			Submissions: []TimelineSubmissionView{
				{Timestamp: "2026-11-19T10:00:00Z", TimestampHuman: "2026-11-19 10:00 UTC", UserID: "ops@test"},
			},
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
	view := StreamTimelineSubstepView{
		Substep: TimelineSubstep{
			SubstepID:     "intake.check",
			Title:         "Check",
			Status:        "todo",
			OrgTask:       true,
			OrgActionable: true,
			Href:          "/app/pv-recovery/i/T1/intake/T1/check",
		},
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
	view := StreamTimelineSubstepView{
		Substep: TimelineSubstep{
			SubstepID: "intake.check",
			Title:     "Check",
			Status:    "active",
			OrgTask:   true,
			Href:      "/app/pv-recovery/i/T1/intake/T1/check",
		},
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

// Org "active" (another role's turn) must not pick up Formata .substep-active,
// and every Org Task status gets its own chip label.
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
		view := StreamTimelineSubstepView{Substep: TimelineSubstep{
			SubstepID: "intake.check",
			Title:     "Check",
			Status:    status,
			OrgTask:   true,
		}}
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
		if strings.Contains(body, "substep-"+status+`"`) {
			t.Fatalf("%s: Org shell must not emit Formata substep-%s class, got:\n%s", status, status, body)
		}
	}
}

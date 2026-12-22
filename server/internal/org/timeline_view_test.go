package org

import (
	"reflect"
	"strings"
	"testing"
)

func TestBuildOrgTimelineStepsEachGroupAndSeed(t *testing.T) {
	cfg := OrgConfig{
		Stream: &StreamConfig{
			Key: "pv-recovery",
			Steps: []StreamStep{
				{Job: "intake"},
				{Job: "lot_processing", Each: &StreamEach{Kind: "lot"}},
			},
		},
		Jobs: OrderedObject{
			Keys: []string{"intake", "lot_processing"},
			Values: map[string]any{
				"intake": Job{
					Title: "Ingresso",
					Tasks: []TaskConfig{
						{"id": "arrive", "title": "Arrive"},
						{"id": "check", "title": "Check", "submit": "many"},
					},
				},
				"lot_processing": Job{
					Title:      "Lavorazione",
					InstanceID: "$.lotId",
					Tasks: []TaskConfig{
						{"id": "startLot", "title": "Apri lotto"},
						{"id": "weigh", "title": "Pesa", "submit": "many"},
					},
				},
			},
		},
	}
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T1", Label: "T1"},
		{JobID: "lot_processing", ID: "L-open", Label: "Lotto L-open"},
	}
	domain.Submissions = []Submission{
		{JobID: "intake", TaskID: "arrive", JobInstanceID: "T1", Timestamp: "2026-11-19T10:00:00Z", UserID: "ops@test"},
		{JobID: "intake", TaskID: "check", JobInstanceID: "T1", Timestamp: "2026-11-19T11:00:00Z", UserID: "ops@test"},
		{JobID: "intake", TaskID: "check", JobInstanceID: "T1", Timestamp: "2026-11-19T12:00:00Z", UserID: "ops@test"},
		{JobID: "lot_processing", TaskID: "startLot", JobInstanceID: "L-open", Timestamp: "2026-11-19T12:30:00Z", UserID: "line@test"},
	}
	timeline := StreamTimeline{Steps: []StreamTimelineStep{
		{
			JobID: "intake", Title: "Ingresso",
			Tasks: []StreamTimelineTask{
				{ID: "arrive", Title: "Arrive", State: TaskStatusDone},
				{ID: "check", Title: "Check", State: TaskStatusTodo},
			},
		},
		{
			JobID: "lot_processing", Title: "Lavorazione",
			Rows: []StreamTimelineRow{
				{
					ID: "L-open", Label: "Lotto L-open",
					Tasks: []StreamTimelineTask{
						{ID: "startLot", Title: "Apri lotto", State: TaskStatusDone},
						{ID: "weigh", Title: "Pesa", State: TaskStatusTodo},
					},
				},
				{
					ID: "L-wait", Label: "Lotto L-wait",
					Tasks: []StreamTimelineTask{
						{ID: "startLot", Title: "Apri lotto", State: TaskStatusTodo},
						{ID: "weigh", Title: "Pesa", State: TaskStatusUpcoming},
					},
				},
			},
		},
	}}

	hrefs := TimelineHrefPolicyFromFocus("pv-recovery", mustTimelineInstance(t, "T1"))
	steps := BuildOrgTimelineSteps(cfg, domain, timeline, hrefs, "", nil)
	if len(steps) != 2 {
		t.Fatalf("steps = %#v", steps)
	}
	if steps[0].Title != "Ingresso" || len(steps[0].Substeps) != 2 || len(steps[0].Rows) != 0 {
		t.Fatalf("once step = %#v", steps[0])
	}
	if steps[0].Substeps[0].Href != "/app/pv-recovery/i/T1/intake/T1/arrive" {
		t.Fatalf("once href = %q", steps[0].Substeps[0].Href)
	}
	if steps[0].Substeps[0].OrgActionable || !steps[0].Substeps[1].OrgActionable {
		t.Fatalf("org todo flags = done=%v todo=%v", steps[0].Substeps[0].OrgActionable, steps[0].Substeps[1].OrgActionable)
	}
	stepsMine := BuildOrgTimelineSteps(cfg, domain, timeline, hrefs, "ops@test", nil)
	if !stepsMine[0].Substeps[0].DoneByMe {
		t.Fatalf("arrive done by ops@test → DoneByMe, got %#v", stepsMine[0].Substeps[0])
	}
	if stepsMine[0].Substeps[1].DoneByMe {
		t.Fatalf("check still todo → not DoneByMe, got %#v", stepsMine[0].Substeps[1])
	}
	if stepsMine[1].Rows[0].Substeps[0].DoneByMe {
		t.Fatalf("startLot by line@test → not DoneByMe for ops, got %#v", stepsMine[1].Rows[0].Substeps[0])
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
	if steps[1].Title != "Lavorazione ×2" || len(steps[1].Rows) != 2 {
		t.Fatalf("each step = %#v", steps[1])
	}
	open := steps[1].Rows[0]
	if len(open.Substeps[0].Submissions) != 1 || open.Substeps[0].OrgActionable {
		t.Fatalf("open startLot submissions/actionable = %#v", open.Substeps[0])
	}
	if !open.Substeps[1].OrgActionable || !open.Substeps[1].SubmitMany || len(open.Substeps[1].Submissions) != 0 {
		t.Fatalf("weigh actionable/submitMany/empty submissions = %#v", open.Substeps[1])
	}
	if open.Substeps[0].Href != "/app/pv-recovery/i/T1/lot_processing/L-open/startLot" {
		t.Fatalf("open href = %q", open.Substeps[0].Href)
	}
	wait := steps[1].Rows[1]
	if len(wait.Substeps[0].Submissions) != 0 {
		t.Fatalf("provisional must not attach submissions, got %#v", wait.Substeps[0].Submissions)
	}
	wantSeed := "/app/pv-recovery/i/T1/lot_processing/new/startLot?seed.lotId=L-wait"
	if wait.Substeps[0].Href != wantSeed {
		t.Fatalf("seed href = %q, want %q", wait.Substeps[0].Href, wantSeed)
	}
	if !wait.Substeps[0].OrgActionable {
		t.Fatalf("provisional can-start must be org-actionable")
	}
	wantWeigh := "/app/pv-recovery/i/T1/lot_processing/new/weigh?seed.lotId=L-wait"
	if wait.Substeps[1].Href != wantWeigh {
		t.Fatalf("provisional non-start href = %q, want %q", wait.Substeps[1].Href, wantWeigh)
	}
}

func TestBuildOrgTimelineStepsStatusRollup(t *testing.T) {
	cfg := OrgConfig{
		Jobs: OrderedObject{
			Keys: []string{"once_mixed", "once_done", "each_action", "each_done", "each_empty", "each_finished"},
			Values: map[string]any{
				"once_mixed": Job{
					Title: "Once mixed",
					Tasks: []TaskConfig{
						{"id": "a", "title": "A"},
						{"id": "b", "title": "B"},
					},
				},
				"once_done": Job{
					Title: "Once done",
					Tasks: []TaskConfig{
						{"id": "a", "title": "A"},
						{"id": "b", "title": "B"},
					},
				},
				"each_action": Job{
					Title:      "Each action",
					InstanceID: "$.lotId",
					Tasks: []TaskConfig{
						{"id": "start", "title": "Start"},
						{"id": "weigh", "title": "Weigh", "submit": "many"},
					},
				},
				"each_done": Job{
					Title:      "Each done",
					InstanceID: "$.lotId",
					Tasks: []TaskConfig{
						{"id": "start", "title": "Start"},
						{"id": "weigh", "title": "Weigh", "submit": "many"},
					},
				},
				"each_empty": Job{
					Title:      "Each empty",
					InstanceID: "$.lotId",
					Tasks: []TaskConfig{
						{"id": "start", "title": "Start"},
					},
				},
				"each_finished": Job{
					Title:      "Each finished",
					InstanceID: "$.lotId",
					Tasks: []TaskConfig{
						{"id": "start", "title": "Start"},
						{"id": "weigh", "title": "Weigh", "submit": "many"},
					},
				},
			},
		},
	}
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{
		{JobID: "once_mixed", ID: "T1"},
		{JobID: "once_done", ID: "T1"},
		{JobID: "each_action", ID: "L1"},
		{JobID: "each_done", ID: "L1"},
		{JobID: "each_finished", ID: "L1"},
	}
	timeline := StreamTimeline{Steps: []StreamTimelineStep{
		{
			JobID: "once_mixed", Title: "Once mixed",
			Tasks: []StreamTimelineTask{
				{ID: "a", Title: "A", State: TaskStatusDone},
				{ID: "b", Title: "B", State: TaskStatusTodo},
			},
		},
		{
			JobID: "once_done", Title: "Once done",
			Tasks: []StreamTimelineTask{
				{ID: "a", Title: "A", State: TaskStatusDone},
				{ID: "b", Title: "B", State: TaskStatusDone},
			},
		},
		{
			JobID: "each_action", Title: "Each action",
			Rows: []StreamTimelineRow{
				{
					ID: "L1", Label: "L1",
					Tasks: []StreamTimelineTask{
						{ID: "start", Title: "Start", State: TaskStatusDone},
						{ID: "weigh", Title: "Weigh", State: TaskStatusTodo},
					},
				},
				{
					ID: "L2", Label: "L2",
					Tasks: []StreamTimelineTask{
						{ID: "start", Title: "Start", State: TaskStatusDone},
						{ID: "weigh", Title: "Weigh", State: TaskStatusDone},
					},
				},
			},
		},
		{
			JobID: "each_done", Title: "Each done",
			Rows: []StreamTimelineRow{
				{
					ID: "L1", Label: "L1", Finished: true,
					Tasks: []StreamTimelineTask{
						{ID: "start", Title: "Start", State: TaskStatusDone},
						{ID: "weigh", Title: "Weigh", State: TaskStatusDone},
					},
				},
			},
		},
		{
			JobID: "each_empty", Title: "Each empty",
			Rows: []StreamTimelineRow{},
		},
		{
			JobID: "each_finished", Title: "Each finished",
			Rows: []StreamTimelineRow{
				{
					ID: "L1", Label: "L1", Finished: true,
					Tasks: []StreamTimelineTask{
						{ID: "start", Title: "Start", State: TaskStatusDone},
						{ID: "weigh", Title: "Weigh", State: TaskStatusTodo},
					},
				},
			},
		},
	}}

	hrefs := TimelineHrefPolicyFromFocus("pv-recovery", mustTimelineInstance(t, "T1"))
	steps := BuildOrgTimelineSteps(cfg, domain, timeline, hrefs, "", nil)
	if len(steps) != 6 {
		t.Fatalf("steps = %#v", steps)
	}

	if steps[0].Status != string(TaskStatusTodo) {
		t.Fatalf("once-step mixed → todo, got %q", steps[0].Status)
	}
	if steps[1].Status != string(TaskStatusDone) {
		t.Fatalf("all done → done, got %q", steps[1].Status)
	}
	if steps[2].Status != string(TaskStatusTodo) {
		t.Fatalf("each-step one todo row → todo, got %q", steps[2].Status)
	}
	if steps[2].Rows[0].Status != string(TaskStatusTodo) {
		t.Fatalf("todo row status = %q", steps[2].Rows[0].Status)
	}
	if steps[3].Status != string(TaskStatusDone) {
		t.Fatalf("each-step all rows done → done, got %q", steps[3].Status)
	}
	if steps[3].Rows[0].Status != string(TaskStatusDone) {
		t.Fatalf("done row status = %q", steps[3].Rows[0].Status)
	}
	if steps[4].Status != "" || steps[4].StatusLabel != "" {
		t.Fatalf("each-step 0 rows → empty status, got status=%q label=%q", steps[4].Status, steps[4].StatusLabel)
	}
	if steps[5].Rows[0].Status != string(TaskStatusTodo) {
		t.Fatalf("finished-ish row still with todo child → todo, got %q", steps[5].Rows[0].Status)
	}
	if steps[5].Status != string(TaskStatusTodo) {
		t.Fatalf("finished-ish step rollup → todo, got %q", steps[5].Status)
	}
	if steps[0].StatusLabel != string(TaskStatusTodo) {
		t.Fatalf("StatusLabel parity = %q", steps[0].StatusLabel)
	}
	if !steps[0].Expanded || !steps[2].Expanded || !steps[5].Expanded {
		t.Fatalf("act-now steps Expanded = %#v %#v %#v", steps[0].Expanded, steps[2].Expanded, steps[5].Expanded)
	}
	if steps[1].Expanded || steps[3].Expanded || steps[4].Expanded {
		t.Fatalf("non-act-now steps Expanded = %#v %#v %#v", steps[1].Expanded, steps[3].Expanded, steps[4].Expanded)
	}
	if !steps[2].Rows[0].Expanded || steps[3].Rows[0].Expanded {
		t.Fatalf("row Expanded todo=%v done=%v", steps[2].Rows[0].Expanded, steps[3].Rows[0].Expanded)
	}
}

func TestOrgTimelineSubmissionsSkipsEmpty(t *testing.T) {
	if got := OrgTimelineSubmissions(OrgConfig{}, EmptyDomain(), "intake", "T1", "arrive"); got != nil {
		t.Fatalf("empty = %#v", got)
	}
}

func TestAppOrgSeededStartTaskPath(t *testing.T) {
	got := AppOrgSeededStartTaskPath("pv-recovery", "T1", "lot_processing", "startLot", "lotId", "L-wait")
	want := "/app/pv-recovery/i/T1/lot_processing/new/startLot?seed.lotId=L-wait"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestAppOrgPreviewPath(t *testing.T) {
	got := AppOrgPreviewPath("pv-recovery", "")
	want := "/app/pv-recovery/preview"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	got = AppOrgPreviewPath("  pv-recovery  ", "")
	if got != want {
		t.Fatalf("trim: got %q, want %q", got, want)
	}
}

func TestAppOrgPreviewPathStampsOrg(t *testing.T) {
	got := AppOrgPreviewPath("pv-recovery", "feragame")
	want := "/app/pv-recovery/preview?org=feragame"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	got = AppOrgPreviewPath("pv-recovery", "  feragame  ")
	if got != want {
		t.Fatalf("trim org: got %q, want %q", got, want)
	}
}

func TestAppOrgPlayTaskPath(t *testing.T) {
	got := AppOrgPlayTaskPath("pv-recovery", "intake", "", "truckArrive")
	want := "/app/pv-recovery/new/intake/new/truckArrive"
	if got != want {
		t.Fatalf("blank jobInstance → new: got %q, want %q", got, want)
	}
	got = AppOrgPlayTaskPath("pv-recovery", "intake", "T1", "truckArrive")
	want = "/app/pv-recovery/new/intake/T1/truckArrive"
	if got != want {
		t.Fatalf("explicit jobInstance: got %q, want %q", got, want)
	}
}

func TestBuildOrgTimelineViewBootTodoHref(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	op := FixtureAllRolesOp()
	view := BuildOrgTimelineView(cfg, EmptyDomain(), op, "pv-recovery", TimelineBoot())
	if view.Mode != TimelineModeBoot {
		t.Fatalf("mode = %q, want %q", view.Mode, TimelineModeBoot)
	}
	if view.Instance != "" {
		t.Fatalf("boot instance = %q, want empty", view.Instance)
	}
	if view.Stream != "pv-recovery" {
		t.Fatalf("stream = %q", view.Stream)
	}
	if len(view.Steps) == 0 || len(view.Steps[0].Substeps) == 0 {
		t.Fatalf("boot steps = %#v", view.Steps)
	}
	start := view.Steps[0].Substeps[0]
	if !start.OrgActionable {
		t.Fatalf("boot start must be orgActionable: %#v", start)
	}
	taskID := strings.TrimPrefix(start.SubstepID, "intake.")
	wantHref := AppOrgPlayTaskPath("pv-recovery", "intake", "", taskID)
	if start.Href != wantHref {
		t.Fatalf("boot href = %q, want %q", start.Href, wantHref)
	}
}

func TestBuildOrgTimelineViewSaysWhichFormsAreServed(t *testing.T) {
	cfg := OrgConfig{
		Stream: &StreamConfig{Key: "s", Steps: []StreamStep{{Job: "intake"}, {Job: "later"}}},
		Jobs: OrderedObject{
			Keys: []string{"intake", "later"},
			Values: map[string]any{
				"intake": Job{Tasks: []TaskConfig{{"id": "arrive", "roles": []any{"r"}}}},
				"later": Job{
					StartsWhen: &StartsWhen{Task: StartsWhenRef{JobID: "intake", TaskID: "arrive"}},
					Tasks:      []TaskConfig{{"id": "open", "roles": []any{"r"}}, {"id": "weigh", "roles": []any{"r"}}},
				},
			},
		},
	}
	view := BuildOrgTimelineView(cfg, EmptyDomain(), OperatorIdentity{Roles: []string{"r"}}, "s", TimelineBoot())
	served := map[string]bool{}
	for _, step := range view.Steps {
		for _, sub := range step.Substeps {
			served[sub.SubstepID] = sub.FormServed
		}
	}
	// A Job that cannot start yet refuses its first form and previews the later ones.
	want := map[string]bool{"intake.arrive": true, "later.open": false, "later.weigh": true}
	if !reflect.DeepEqual(served, want) {
		t.Fatalf("served = %v, want %v", served, want)
	}
}

func TestBuildOrgTimelineViewBootPreviewEachFormsNoRows(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	op := FixtureAllRolesOp()
	view := BuildOrgTimelineView(cfg, EmptyDomain(), op, "pv-recovery", TimelineBootPreview())
	if view.Mode != TimelineModeBoot {
		t.Fatalf("mode = %q, want %q", view.Mode, TimelineModeBoot)
	}
	if len(view.Steps) < 2 {
		t.Fatalf("preview steps = %#v", view.Steps)
	}
	start := view.Steps[0].Substeps[0]
	if start.OrgActionable {
		t.Fatalf("preview start must not be orgActionable: %#v", start)
	}
	if start.Href == "" {
		t.Fatal("preview start needs href for locked form panel")
	}
	lots := view.Steps[1]
	if len(lots.Rows) != 0 {
		t.Fatalf("preview each rows = %#v, want none", lots.Rows)
	}
	if len(lots.Substeps) == 0 {
		t.Fatal("preview each must expose Task substeps (form-only)")
	}
	for _, sub := range lots.Substeps {
		if sub.OrgActionable {
			t.Fatalf("preview each substep actionable: %#v", sub)
		}
		if sub.Href == "" {
			t.Fatalf("preview each substep missing href: %#v", sub)
		}
	}
	for _, step := range view.Steps {
		if step.Expanded != actNowHint(TaskStatus(step.Status)) {
			t.Fatalf("BootPreview step expanded must be the act-now hint only, step %#v", step)
		}
	}
}

func TestBuildOrgTimelineViewInstanceMode(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	op := FixtureAllRolesOp()
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{{JobID: "intake", ID: "T1", Label: "Truck T1"}}
	view := BuildOrgTimelineView(cfg, domain, op, "pv-recovery", mustTimelineInstance(t, "T1"))
	if view.Mode != TimelineModeInstance {
		t.Fatalf("mode = %q, want %q", view.Mode, TimelineModeInstance)
	}
	if view.Instance != "T1" {
		t.Fatalf("instance = %q", view.Instance)
	}
	if view.Label != "Camion" {
		t.Fatalf("label = %q, want Camion", view.Label)
	}
	if len(view.Steps) == 0 || len(view.Steps[0].Substeps) == 0 {
		t.Fatalf("instance steps = %#v", view.Steps)
	}
	href := view.Steps[0].Substeps[0].Href
	if !strings.HasPrefix(href, "/app/pv-recovery/i/T1/") {
		t.Fatalf("instance href = %q", href)
	}
}

func TestBuildOrgTimelineViewDoneInstanceKeepsActNowHintOnly(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	cfg, domain := finishedStreamFixture()
	view := BuildOrgTimelineView(cfg, domain, op, "pv-recovery", mustTimelineInstance(t, "T1"))
	if view.Status != StreamInstanceDone {
		t.Fatalf("status = %q, want done", view.Status)
	}
	if len(view.Steps) == 0 {
		t.Fatal("expected steps")
	}
	for _, step := range view.Steps {
		if step.Expanded {
			t.Fatalf("done instance step must not be expanded (open state is presentation), step %#v", step)
		}
		for _, row := range step.Rows {
			if row.Expanded {
				t.Fatalf("done instance row must not be expanded, row %#v", row)
			}
		}
	}
}

func TestBuildOrgTimelineRoleBadgesFromRoleDefs(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	op := FixtureAllRolesOp()
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{{JobID: "intake", ID: "T1", Label: "Truck T1"}}
	view := BuildOrgTimelineView(cfg, domain, op, "pv-recovery", mustTimelineInstance(t, "T1"))
	if len(view.Steps) == 0 {
		t.Fatal("expected intake step")
	}
	var truckArrive *TimelineSubstepDTO
	for i := range view.Steps[0].Substeps {
		sub := &view.Steps[0].Substeps[i]
		if sub.SubstepID == "intake.truckArrive" {
			truckArrive = sub
			break
		}
	}
	if truckArrive == nil {
		t.Fatalf("truckArrive missing: %#v", view.Steps[0].Substeps)
	}
	if len(truckArrive.RoleBadges) != 1 {
		t.Fatalf("truckArrive roleBadges = %#v, want 1", truckArrive.RoleBadges)
	}
	badge := truckArrive.RoleBadges[0]
	if badge.ID != "administration" || badge.Label != "Administration" || badge.Palette != "blue" {
		t.Fatalf("truckArrive badge = %#v, want administration/Administration/blue", badge)
	}

	cfg.Jobs = OrderedObject{
		Keys: []string{"intake"},
		Values: map[string]any{
			"intake": Job{
				Title: "Ingresso",
				Tasks: []TaskConfig{
					{"id": "weigh", "title": "Pesa", "roles": []any{"line", "logistic"}},
				},
			},
		},
	}
	badges := roleBadgesForPath(cfg, TaskPathRef{JobID: "intake", TaskID: "weigh"})
	if len(badges) != 2 {
		t.Fatalf("multi badges = %#v", badges)
	}
	if badges[0].ID != "line" || badges[0].Palette != "orange" {
		t.Fatalf("line badge = %#v", badges[0])
	}
	if badges[1].ID != "logistic" || badges[1].Palette != "cyan" {
		t.Fatalf("logistic badge = %#v", badges[1])
	}
}

func TestBuildOrgTimelineStepsForMyRole(t *testing.T) {
	cfg := OrgConfig{
		Jobs: OrderedObject{
			Keys: []string{"intake"},
			Values: map[string]any{
				"intake": Job{
					Title: "Ingresso",
					Tasks: []TaskConfig{
						{"id": "mineUpcoming", "title": "Mine upcoming", "roles": []any{"ops"}},
						{"id": "otherActive", "title": "Other active", "roles": []any{"office"}},
						{"id": "mineDone", "title": "Mine done", "roles": []any{"ops"}},
						{"id": "mineTodo", "title": "Mine todo", "roles": []any{"ops"}},
					},
				},
			},
		},
	}
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{{JobID: "intake", ID: "T1"}}
	domain.Submissions = []Submission{
		{JobID: "intake", TaskID: "mineDone", JobInstanceID: "T1", Timestamp: "2026-11-19T10:00:00Z", UserID: "someone-else"},
	}
	timeline := StreamTimeline{Steps: []StreamTimelineStep{{
		JobID: "intake", Title: "Ingresso",
		Tasks: []StreamTimelineTask{
			{ID: "mineUpcoming", Title: "Mine upcoming", State: TaskStatusUpcoming},
			{ID: "otherActive", Title: "Other active", State: TaskStatusActive},
			{ID: "mineDone", Title: "Mine done", State: TaskStatusDone},
			{ID: "mineTodo", Title: "Mine todo", State: TaskStatusTodo},
		},
	}}}
	hrefs := TimelineHrefPolicyFromFocus("pv-recovery", mustTimelineInstance(t, "T1"))
	steps := BuildOrgTimelineSteps(cfg, domain, timeline, hrefs, "", []string{"ops"})
	if len(steps) != 1 || len(steps[0].Substeps) != 4 {
		t.Fatalf("steps = %#v", steps)
	}
	upcoming, other, done, todo := steps[0].Substeps[0], steps[0].Substeps[1], steps[0].Substeps[2], steps[0].Substeps[3]

	if !upcoming.ForMyRole {
		t.Fatalf("my-role upcoming → forMyRole true, got %#v", upcoming)
	}
	if other.ForMyRole {
		t.Fatalf("other-role active → forMyRole false, got %#v", other)
	}
	if !done.ForMyRole {
		t.Fatalf("my-role done → forMyRole true, got %#v", done)
	}
	if done.DoneByMe {
		t.Fatalf("done by someone-else → not DoneByMe, got %#v", done)
	}
	if !todo.OrgActionable || !todo.ForMyRole {
		t.Fatalf("todo → orgActionable+forMyRole true, got %#v", todo)
	}
}

func TestBuildOrgTimelineStepsDoneByMeIdleNever(t *testing.T) {
	cfg := OrgConfig{
		Jobs: OrderedObject{
			Keys: []string{"intake"},
			Values: map[string]any{
				"intake": Job{
					Title: "Ingresso",
					Tasks: []TaskConfig{
						{"id": "recheck", "title": "Recheck", "submit": "many"},
					},
				},
			},
		},
	}
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{{JobID: "intake", ID: "T1"}}
	domain.Submissions = []Submission{
		{JobID: "intake", TaskID: "recheck", JobInstanceID: "T1", Timestamp: "2026-11-19T10:00:00Z", UserID: "ops@test"},
	}
	timeline := StreamTimeline{Steps: []StreamTimelineStep{{
		JobID: "intake", Title: "Ingresso",
		Tasks: []StreamTimelineTask{
			{ID: "recheck", Title: "Recheck", State: TaskStatusIdle},
		},
	}}}
	hrefs := TimelineHrefPolicyFromFocus("pv-recovery", mustTimelineInstance(t, "T1"))
	steps := BuildOrgTimelineSteps(cfg, domain, timeline, hrefs, "ops@test", nil)
	if len(steps) != 1 || len(steps[0].Substeps) != 1 {
		t.Fatalf("steps = %#v", steps)
	}
	idle := steps[0].Substeps[0]
	if idle.Status != string(TaskStatusIdle) || idle.DoneByMe {
		t.Fatalf("idle with viewer submission → not DoneByMe, got %#v", idle)
	}
}

func TestBuildOrgTimelineViewWithReadOnlyHrefPolicy(t *testing.T) {
	cfg := OrgConfig{
		Jobs: OrderedObject{
			Keys: []string{"intake"},
			Values: map[string]any{
				"intake": Job{
					Title: "Ingresso",
					Tasks: []TaskConfig{
						{"id": "arrive", "title": "Arrive"},
						{"id": "check", "title": "Check"},
					},
				},
			},
		},
	}
	op := OperatorIdentity{Org: "feragame", UserID: "ops@test"}
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{{JobID: "intake", ID: "T1", Label: "Truck T1"}}
	domain.Submissions = []Submission{
		{JobID: "intake", TaskID: "arrive", JobInstanceID: "T1", Timestamp: "2026-11-19T10:00:00Z", UserID: "ops@test"},
	}
	focus := mustTimelineInstance(t, "T1")
	timeline := StreamTimeline{Steps: []StreamTimelineStep{{
		JobID: "intake", Title: "Ingresso",
		Tasks: []StreamTimelineTask{
			{ID: "arrive", Title: "Arrive", State: TaskStatusDone},
			{ID: "check", Title: "Check", State: TaskStatusTodo},
		},
	}}}

	hrefs := ReadOnlyTimelineHrefPolicy("pv-recovery", focus)
	steps := BuildOrgTimelineSteps(cfg, domain, timeline, hrefs, "", nil)
	if len(steps) != 1 || len(steps[0].Substeps) != 2 {
		t.Fatalf("steps = %#v", steps)
	}
	arrive, check := steps[0].Substeps[0], steps[0].Substeps[1]
	if arrive.Href != "" || check.Href != "" {
		t.Fatalf("read-only hrefs must be empty, got arrive=%q check=%q", arrive.Href, check.Href)
	}
	if arrive.OrgActionable || check.OrgActionable {
		t.Fatalf("read-only must force OrgActionable false, got arrive=%v check=%v", arrive.OrgActionable, check.OrgActionable)
	}
	if len(arrive.Submissions) == 0 {
		t.Fatal("read-only must still resolve submissions via Focus instance id")
	}

	view := BuildOrgTimelineViewWith(cfg, domain, op, "pv-recovery", focus, hrefs)
	if view.Mode != TimelineModeInstance || view.Instance != "T1" {
		t.Fatalf("view = %#v", view)
	}
}

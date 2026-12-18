package org

import (
	"testing"
	"time"
)

func TestViewerScopedStatus(t *testing.T) {
	cases := []struct {
		name           string
		readiness      taskReadiness
		eligible       bool
		hasManyHistory bool
		want           TaskStatus
	}{
		{"ready, viewer role", taskReady, true, false, TaskStatusTodo},
		{"ready, other role", taskReady, false, false, TaskStatusActive},
		{"ready many with history stays role-split", taskReady, false, true, TaskStatusActive},
		{"not ready, no history", taskNotReady, true, false, TaskStatusUpcoming},
		{"not ready many with history", taskNotReady, true, true, TaskStatusIdle},
		{"finished", taskFinished, true, false, TaskStatusDone},
		{"finished many", taskFinished, false, true, TaskStatusDone},
	}
	for _, tc := range cases {
		if got := viewerScopedStatus(tc.readiness, tc.eligible, tc.hasManyHistory); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func mustTimelineInstance(t *testing.T, id string) TimelineFocus {
	t.Helper()
	focus, err := TimelineInstance(id)
	if err != nil {
		t.Fatalf("TimelineInstance(%q): %v", id, err)
	}
	return focus
}

func TestProjectStreamTimelineBootEmptyDomainAnchorTodo(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	op := FixtureAllRolesOp()

	tl := ProjectStreamTimeline(cfg, EmptyDomain(), op, TimelineBoot())
	if len(tl.Steps) != 2 {
		t.Fatalf("steps = %#v, want intake + lot_processing", tl.Steps)
	}

	intake := tl.Steps[0]
	if intake.JobID != "intake" || len(intake.Rows) != 0 {
		t.Fatalf("intake step = %#v", intake)
	}
	if len(intake.Tasks) == 0 {
		t.Fatal("intake tasks empty")
	}
	if intake.Tasks[0].State != TaskStatusTodo {
		t.Fatalf("anchor first task = %q (%s), want todo", intake.Tasks[0].State, intake.Tasks[0].ID)
	}
	for i := 1; i < len(intake.Tasks); i++ {
		if intake.Tasks[i].State != TaskStatusUpcoming {
			t.Fatalf("intake task[%d] = %#v, want upcoming", i, intake.Tasks[i])
		}
	}

	lots := tl.Steps[1]
	if lots.JobID != "lot_processing" {
		t.Fatalf("lots job = %q", lots.JobID)
	}
	if len(lots.Rows) != 0 {
		t.Fatalf("boot each rows = %#v, want none", lots.Rows)
	}
	if len(lots.Tasks) != 0 {
		t.Fatalf("boot each tasks = %#v, want none", lots.Tasks)
	}
}

func TestProjectStreamTimelineBootPreviewEachAsTasksNoRows(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	op := FixtureAllRolesOp()

	tl := ProjectStreamTimeline(cfg, EmptyDomain(), op, TimelineBootPreview())
	if len(tl.Steps) != 2 {
		t.Fatalf("steps = %#v, want intake + lot_processing", tl.Steps)
	}

	intake := tl.Steps[0]
	if len(intake.Tasks) == 0 {
		t.Fatal("preview intake tasks empty")
	}
	if intake.Tasks[0].State != TaskStatusTodo {
		t.Fatalf("preview anchor first = %#v, want todo (SPA force-locks)", intake.Tasks[0])
	}

	lots := tl.Steps[1]
	if lots.JobID != "lot_processing" {
		t.Fatalf("lots job = %q", lots.JobID)
	}
	if len(lots.Rows) != 0 {
		t.Fatalf("preview each rows = %#v, want none (form-only, no hollow lots)", lots.Rows)
	}
	if len(lots.Tasks) == 0 {
		t.Fatal("preview each must emit chrome Tasks")
	}
	for i, task := range lots.Tasks {
		if task.State != TaskStatusUpcoming {
			t.Fatalf("preview each task[%d] = %#v, want upcoming", i, task)
		}
	}
}

func streamProjectionCfg() OrgConfig {
	cfg := streamWorklistCfg()
	intake := cfg.Jobs.Values["intake"].(Job)
	intake.Title = "Ingresso"
	cfg.Jobs.Values["intake"] = intake
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	lp.Title = "Lavorazione"
	lp.Label = "'Lotto ' & $.lotId"
	cfg.Jobs.Values["lot_processing"] = lp
	return cfg
}

func TestListStreamInstancesListsIdLabelCreatedStatus(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	cfg := streamProjectionCfg()
	domain := EmptyDomain()
	domain.Entities = map[string]EntityMap{
		"lot": {
			"L1": {"truckId": "T1", "status": "registered"},
			"L2": {"truckId": "T1", "status": "registered"},
		},
	}
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T1", Label: "Truck T1"},
		{JobID: "intake", ID: "T2", Label: "Truck T2"},
	}
	domain.Submissions = []Submission{
		{
			JobID: "intake", TaskID: "arrive", JobInstanceID: "T1",
			Timestamp: "2026-11-19T10:00:00Z", UserID: "u", Facts: map[string]any{},
		},
		{
			JobID: "intake", TaskID: "check", JobInstanceID: "T1",
			Timestamp: "2026-11-19T11:00:00Z", UserID: "u", Facts: map[string]any{},
		},
		{
			JobID: "intake", TaskID: "arrive", JobInstanceID: "T2",
			Timestamp: "2026-11-19T12:00:00Z", UserID: "u", Facts: map[string]any{},
		},
	}

	list := ListStreamInstances(cfg, domain, op)
	if len(list) != 2 {
		t.Fatalf("len = %d, want 2", len(list))
	}
	a := list[0]
	if a.ID != "T1" || a.Label != "truck" {
		t.Fatalf("first = %#v", a)
	}
	if a.CreatedAt != "2026-11-19T10:00:00Z" {
		t.Fatalf("CreatedAt = %q", a.CreatedAt)
	}
	if a.Status != StreamInstanceActive {
		t.Fatalf("T1 status = %q, want active (each rows unfinished)", a.Status)
	}

	b := list[1]
	if b.ID != "T2" || b.Status != StreamInstanceActive {
		t.Fatalf("T2 = %#v", b)
	}
	if b.CreatedAt != "2026-11-19T12:00:00Z" {
		t.Fatalf("T2 CreatedAt = %q", b.CreatedAt)
	}
}

// finishedStreamFixture is one stream instance whose anchor and its only lot are finished.
func finishedStreamFixture() (OrgConfig, Domain) {
	cfg := streamProjectionCfg()
	intake := cfg.Jobs.Values["intake"].(Job)
	intake.Tasks = []TaskConfig{
		{"id": "arrive", "roles": []any{"ops"}, "submit": "once"},
		{"id": "register", "roles": []any{"ops"}, "submit": "many", "doneWhen": "true"},
		{"id": "check", "roles": []any{"ops"}, "submit": "once"},
	}
	cfg.Jobs.Values["intake"] = intake
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	lp.Tasks = []TaskConfig{
		{
			"id": "start", "roles": []any{"ops"},
			"readyWhen":     `$count($domain.lot.*[truckId = $stream.id and $not(status = "open")]) >= 1`,
			"blockedReason": `'no eligible lots on ' & $stream.id`,
		},
		{"id": "weigh", "roles": []any{"ops"}, "submit": "many", "doneWhen": "true"},
		{"id": "close", "roles": []any{"ops"}, "submit": "once"},
	}
	cfg.Jobs.Values["lot_processing"] = lp

	domain := EmptyDomain()
	domain.Entities = map[string]EntityMap{
		"lot": {"L1": {"truckId": "T1", "status": "fullyProcessed"}},
	}
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T1", Label: "T1"},
		{JobID: "lot_processing", ID: "L1", Label: "Lotto L1"},
	}
	domain.Submissions = []Submission{
		sub("intake", "arrive", "T1"),
		sub("intake", "check", "T1"),
		sub("lot_processing", "start", "L1"),
		sub("lot_processing", "close", "L1"),
	}
	return cfg, domain
}

func TestListStreamInstancesDoneWhenAnchorAndEachFinished(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	cfg, domain := finishedStreamFixture()

	list := ListStreamInstances(cfg, domain, op)
	if len(list) != 1 {
		t.Fatalf("len = %d", len(list))
	}
	if list[0].Status != StreamInstanceDone {
		t.Fatalf("status = %q, want done", list[0].Status)
	}
}

func TestProjectStreamInstanceSummaryFoundMissingDone(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	cfg := streamProjectionCfg()
	domain := EmptyDomain()
	domain.Entities = map[string]EntityMap{
		"lot": {
			"L1": {"truckId": "T1", "status": "registered"},
		},
	}
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T1", Label: "Truck T1"},
		{JobID: "intake", ID: "T2", Label: "Truck T2"},
	}
	domain.Submissions = []Submission{
		{
			JobID: "intake", TaskID: "arrive", JobInstanceID: "T1",
			Timestamp: "2026-11-19T10:00:00Z", UserID: "u", Facts: map[string]any{},
		},
	}

	got, ok := ProjectStreamInstanceSummary(cfg, domain, op, "T1")
	if !ok {
		t.Fatal("T1: want found")
	}
	if got.ID != "T1" || got.Label != "truck" || got.Status != StreamInstanceActive {
		t.Fatalf("T1 = %#v", got)
	}
	if got.CreatedAt != "2026-11-19T10:00:00Z" {
		t.Fatalf("CreatedAt = %q", got.CreatedAt)
	}

	if _, ok := ProjectStreamInstanceSummary(cfg, domain, op, "missing"); ok {
		t.Fatal("missing id: want !ok")
	}

	doneCfg, doneDomain := finishedStreamFixture()
	done, ok := ProjectStreamInstanceSummary(doneCfg, doneDomain, op, "T1")
	if !ok {
		t.Fatal("finished T1: want found")
	}
	if done.Status != StreamInstanceDone {
		t.Fatalf("finished status = %q, want done", done.Status)
	}

	list := ListStreamInstances(cfg, domain, op)
	for _, summary := range list {
		projected, ok := ProjectStreamInstanceSummary(cfg, domain, op, summary.ID)
		if !ok {
			t.Fatalf("List id %q: Project !ok", summary.ID)
		}
		if projected != summary {
			t.Fatalf("List[%s]=%#v Project=%#v", summary.ID, summary, projected)
		}
	}
}

func TestStreamInstanceFinishedAgreesAcrossLookups(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	cfg, domain := finishedStreamFixture()
	partial := cloneDomain(domain)
	partial.Submissions = partial.Submissions[:len(partial.Submissions)-1]

	for name, tc := range map[string]struct {
		domain Domain
		want   bool
	}{"finished": {domain, true}, "lot close missing": {partial, false}} {
		t.Run(name, func(t *testing.T) {
			ev := configExprDomain(cfg, tc.domain, time.Now())
			members := resolveStreamMembers(cfg, ev, "T1")
			wl := projectWorklist(cfg, ev, op, members.stream, members)
			if got := streamInstanceFinished(members, worklistFinished(wl)); got != tc.want {
				t.Fatalf("worklist lookup = %v, want %v", got, tc.want)
			}
			byAddress := func(jobID, id string) bool { return jobInstanceFinished(cfg, ev, jobID, id) }
			if got := streamInstanceFinished(members, byAddress); got != tc.want {
				t.Fatalf("address lookup = %v, want %v", got, tc.want)
			}
		})
	}
	ev := configExprDomain(cfg, domain, time.Now())
	if jobInstanceFinished(cfg, ev, "intake", "missing") {
		t.Fatal("a Job instance that does not exist is not finished")
	}
}

func TestProjectStreamTimelineOnceAndEachNotYetStarted(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	cfg := streamProjectionCfg()
	// Eligible lots exist → start readyWhen true on provisional each rows.
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	lp.Tasks = []TaskConfig{
		{
			"id": "start", "roles": []any{"ops"}, "title": "Apri lotto",
			"readyWhen":     `$count($domain.lot.*[truckId = $stream.id and $not(status = "open")]) >= 1`,
			"blockedReason": `'no eligible lots on ' & $stream.id`,
		},
		{"id": "weigh", "roles": []any{"ops"}, "submit": "many", "title": "Pesa"},
		{"id": "close", "roles": []any{"ops"}, "title": "Chiudi"},
	}
	cfg.Jobs.Values["lot_processing"] = lp

	domain := EmptyDomain()
	domain.Entities = map[string]EntityMap{
		"lot": {
			"L-A1": {"truckId": "T-A", "status": "registered"},
			"L-A2": {"truckId": "T-A", "status": "registered"},
		},
	}
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T-A", Label: "T-A"},
	}
	domain.Submissions = []Submission{
		sub("intake", "arrive", "T-A"),
	}

	tl := ProjectStreamTimeline(cfg, domain, op, mustTimelineInstance(t, "T-A"))
	if len(tl.Steps) != 2 {
		t.Fatalf("steps = %#v", tl.Steps)
	}
	intake := tl.Steps[0]
	if intake.JobID != "intake" || len(intake.Rows) != 0 {
		t.Fatalf("intake step = %#v", intake)
	}
	if len(intake.Tasks) != 3 {
		t.Fatalf("intake tasks = %#v", intake.Tasks)
	}
	if intake.Tasks[0].State != TaskStatusDone {
		t.Fatalf("arrive = %q, want done", intake.Tasks[0].State)
	}
	if intake.Tasks[2].State != TaskStatusTodo {
		t.Fatalf("check = %q, want todo", intake.Tasks[2].State)
	}

	lots := tl.Steps[1]
	if lots.JobID != "lot_processing" || len(lots.Tasks) != 0 {
		t.Fatalf("lots step = %#v", lots)
	}
	if len(lots.Rows) != 2 {
		t.Fatalf("rows = %#v, want 2 not-yet-started", lots.Rows)
	}
	for _, row := range lots.Rows {
		if row.Finished {
			t.Fatalf("row %s should not be finished", row.ID)
		}
		wantLabel := "lot " + row.ID
		if row.Label != wantLabel {
			t.Fatalf("label = %q, want %q", row.Label, wantLabel)
		}
		if len(row.Tasks) != 3 {
			t.Fatalf("row tasks = %#v", row.Tasks)
		}
		if row.Tasks[0].State != TaskStatusTodo {
			t.Fatalf("start on %s = %q, want todo", row.ID, row.Tasks[0].State)
		}
		if row.Tasks[1].State != TaskStatusUpcoming || row.Tasks[2].State != TaskStatusUpcoming {
			t.Fatalf("later tasks on %s = %#v", row.ID, row.Tasks)
		}
	}
}

func TestProjectStreamTimelineNotYetStartedShowsBlockedReason(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	cfg := streamProjectionCfg()
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	lp.Tasks = []TaskConfig{
		{
			"id": "start", "roles": []any{"ops"},
			"readyWhen":     `$count($domain.lot.*[truckId = $stream.id and status = "open"]) = 0 and $count($domain.lot.*[truckId = $stream.id and $not(status = "fullyProcessed") and $not(status = "open")]) >= 1`,
			"blockedReason": `'Linea occupata on ' & $stream.id`,
		},
		{"id": "weigh", "roles": []any{"ops"}, "submit": "many"},
		{"id": "close", "roles": []any{"ops"}},
	}
	cfg.Jobs.Values["lot_processing"] = lp

	domain := EmptyDomain()
	domain.Entities = map[string]EntityMap{
		"lot": {
			"L-open": {"truckId": "T-A", "status": "open"},
			"L-wait": {"truckId": "T-A", "status": "registered"},
		},
	}
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T-A", Label: "T-A"},
		{JobID: "lot_processing", ID: "L-open", Label: "Lotto L-open"},
	}
	domain.Submissions = []Submission{
		sub("intake", "arrive", "T-A"),
		sub("lot_processing", "start", "L-open"),
	}

	tl := ProjectStreamTimeline(cfg, domain, op, mustTimelineInstance(t, "T-A"))
	lots := tl.Steps[1]
	var waiting *StreamTimelineRow
	for i := range lots.Rows {
		if lots.Rows[i].ID == "L-wait" {
			waiting = &lots.Rows[i]
			break
		}
	}
	if waiting == nil {
		t.Fatalf("missing L-wait row: %#v", lots.Rows)
	}
	start := waiting.Tasks[0]
	if start.State != TaskStatusUpcoming {
		t.Fatalf("start state = %q, want upcoming", start.State)
	}
	if start.BlockedReason != "Linea occupata on T-A" {
		t.Fatalf("blockedReason = %q", start.BlockedReason)
	}
}

func TestProjectStreamTimelineMapsEveryWorklistStatusIncludingBlockedReason(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	other := OperatorIdentity{UserID: "v", Org: "synth", Roles: []string{"office"}}
	cfg := streamProjectionCfg()
	intake := cfg.Jobs.Values["intake"].(Job)
	intake.Tasks = []TaskConfig{
		{"id": "arrive", "roles": []any{"ops"}},
		{"id": "register", "roles": []any{"ops"}, "submit": "many"},
		{
			"id": "office", "roles": []any{"office"},
		},
		{
			"id": "check", "roles": []any{"ops"},
			"readyWhen":     `false`,
			"blockedReason": `'waiting on weigh for ' & $stream.id`,
		},
	}
	cfg.Jobs.Values["intake"] = intake
	cfg.Stream.Steps = []StreamStep{{Job: "intake"}}

	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{{JobID: "intake", ID: "T1", Label: "T1"}}
	domain.Submissions = []Submission{sub("intake", "arrive", "T1")}

	tlOps := ProjectStreamTimeline(cfg, domain, op, mustTimelineInstance(t, "T1"))
	tasks := tlOps.Steps[0].Tasks
	byID := map[string]StreamTimelineTask{}
	for _, task := range tasks {
		byID[task.ID] = task
	}
	if byID["arrive"].State != TaskStatusDone {
		t.Fatalf("arrive = %q", byID["arrive"].State)
	}
	if byID["register"].State != TaskStatusTodo {
		t.Fatalf("register todo = %q", byID["register"].State)
	}
	if byID["office"].State != TaskStatusActive {
		t.Fatalf("office active = %q", byID["office"].State)
	}
	if byID["check"].State != TaskStatusUpcoming {
		t.Fatalf("check upcoming = %q", byID["check"].State)
	}
	if byID["check"].BlockedReason != "waiting on weigh for T1" {
		t.Fatalf("blockedReason = %q", byID["check"].BlockedReason)
	}

	tlOffice := ProjectStreamTimeline(cfg, domain, other, mustTimelineInstance(t, "T1"))
	officeTasks := tlOffice.Steps[0].Tasks
	officeByID := map[string]StreamTimelineTask{}
	for _, task := range officeTasks {
		officeByID[task.ID] = task
	}
	if officeByID["office"].State != TaskStatusTodo {
		t.Fatalf("office for office role = %q, want todo", officeByID["office"].State)
	}
	if officeByID["register"].State != TaskStatusActive {
		t.Fatalf("register for office = %q, want active", officeByID["register"].State)
	}
}

func TestProjectStreamTimelineExistingEachRowFinished(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	cfg := streamProjectionCfg()
	intake := cfg.Jobs.Values["intake"].(Job)
	intake.Tasks = []TaskConfig{
		{"id": "arrive", "roles": []any{"ops"}, "submit": "once"},
		{"id": "register", "roles": []any{"ops"}, "submit": "many", "doneWhen": "true"},
		{"id": "check", "roles": []any{"ops"}, "submit": "once"},
	}
	cfg.Jobs.Values["intake"] = intake
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	lp.Tasks = []TaskConfig{
		{"id": "start", "roles": []any{"ops"}},
		{"id": "weigh", "roles": []any{"ops"}, "submit": "many", "doneWhen": "true"},
		{"id": "close", "roles": []any{"ops"}},
	}
	cfg.Jobs.Values["lot_processing"] = lp

	domain := EmptyDomain()
	domain.Entities = map[string]EntityMap{
		"lot": {"L1": {"truckId": "T1", "status": "fullyProcessed"}},
	}
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T1", Label: "T1"},
		{JobID: "lot_processing", ID: "L1", Label: "Lotto L1"},
	}
	domain.Submissions = []Submission{
		sub("intake", "arrive", "T1"),
		sub("intake", "check", "T1"),
		sub("lot_processing", "start", "L1"),
		sub("lot_processing", "close", "L1"),
	}

	tl := ProjectStreamTimeline(cfg, domain, op, mustTimelineInstance(t, "T1"))
	intakeByID := map[string]StreamTimelineTask{}
	for _, task := range tl.Steps[0].Tasks {
		intakeByID[task.ID] = task
	}
	if intakeByID["register"].State != TaskStatusDone {
		t.Fatalf("register many doneWhen = %q, want done", intakeByID["register"].State)
	}
	row := tl.Steps[1].Rows[0]
	if row.ID != "L1" || !row.Finished {
		t.Fatalf("row = %#v", row)
	}
	if row.Label != "lot L1" {
		t.Fatalf("label = %q", row.Label)
	}
	if row.Tasks[0].State != TaskStatusDone || row.Tasks[1].State != TaskStatusDone || row.Tasks[2].State != TaskStatusDone {
		t.Fatalf("tasks = %#v", row.Tasks)
	}
}

func TestFormatEntityInstanceLabel(t *testing.T) {
	if got := formatEntityInstanceLabel("lotto", "L1"); got != "lotto L1" {
		t.Fatalf("got %q", got)
	}
	if got := formatEntityInstanceLabel("", "B7"); got != "B7" {
		t.Fatalf("empty One = %q", got)
	}
}

// slotsFixture is one truck with two lots on the lot_processing step: L-A1 has started
// its Job instance, L-A2 has not.
func slotsFixture(t *testing.T, op OperatorIdentity, startReady string) (OrgConfig, *exprDomain, Job, StreamStep, WorklistJob, *streamMembers) {
	t.Helper()
	cfg := streamProjectionCfg()
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	lp.Tasks = []TaskConfig{
		{"id": "start", "roles": []any{"ops"}, "title": "Apri lotto", "readyWhen": startReady, "blockedReason": `'busy on ' & $stream.id`},
		{"id": "weigh", "roles": []any{"ops"}, "submit": "many", "title": "Pesa"},
		{"id": "close", "roles": []any{"office"}, "title": "Chiudi"},
	}
	cfg.Jobs.Values["lot_processing"] = lp
	domain := EmptyDomain()
	domain.Entities = map[string]EntityMap{
		"lot": {
			"L-A1": {"truckId": "T-A", "status": "open"},
			"L-A2": {"truckId": "T-A", "status": "registered"},
		},
	}
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T-A", Label: "T-A"},
		{JobID: "lot_processing", ID: "L-A1", Label: "Lotto L-A1"},
	}
	domain.Submissions = []Submission{sub("intake", "arrive", "T-A"), sub("lot_processing", "start", "L-A1")}

	ev := configExprDomain(cfg, domain, time.Now())
	board := projectOpenInstanceBoard(cfg, ev, op, "T-A")
	var step StreamStep
	for _, st := range cfg.Stream.Steps {
		if st.Each != nil {
			step = st
		}
	}
	job, ok := AsJob(cfg.Jobs.Values["lot_processing"])
	if !ok {
		t.Fatal("lot_processing is not a Job")
	}
	wlJob, _ := worklistJobByID(board.wl, "lot_processing")
	return cfg, ev, job, step, wlJob, board.members
}

func TestNotStartedTaskStatusesFirstTaskReadinessAndRoles(t *testing.T) {
	ops := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	office := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"office"}}
	for _, tc := range []struct {
		name      string
		op        OperatorIdentity
		ready     string
		wantStart TaskStatus
		wantBlock string
	}{
		{"ready and eligible is todo", ops, "true", TaskStatusTodo, ""},
		{"ready but not eligible is active", office, "true", TaskStatusActive, ""},
		{"not ready is upcoming with its reason", ops, "false", TaskStatusUpcoming, "busy on T-A"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, ev, job, _, wlJob, members := slotsFixture(t, tc.op, tc.ready)
			statuses, blocked := notStartedTaskStatuses(ev, job, wlJob, tc.op, members.stream, "")
			if statuses["start"] != tc.wantStart || statuses["weigh"] != TaskStatusUpcoming || statuses["close"] != TaskStatusUpcoming {
				t.Fatalf("statuses = %#v, want start %q and the rest upcoming", statuses, tc.wantStart)
			}
			if blocked["start"] != tc.wantBlock || (tc.wantBlock == "" && len(blocked) != 0) {
				t.Fatalf("blocked = %#v, want %q", blocked, tc.wantBlock)
			}
		})
	}
	if statuses, blocked := notStartedTaskStatuses(newExprDomain(EmptyDomain(), nil, ""), Job{}, WorklistJob{}, ops, nil, ""); len(statuses) != 0 || blocked != nil {
		t.Fatalf("a Job with no Tasks has no statuses, got %#v %#v", statuses, blocked)
	}
}

func TestEachStepSlotsStartedAndNotStarted(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	_, ev, job, step, wlJob, members := slotsFixture(t, op, "true")
	slots := eachStepSlots(ev, job, step, wlJob, op, members)
	if len(slots) != 2 {
		t.Fatalf("slots = %#v, want one per member", slots)
	}
	byID := map[string]stepSlot{}
	for _, s := range slots {
		byID[s.ID] = s
	}
	started, waiting := byID["L-A1"], byID["L-A2"]
	if !started.Started || started.Tasks["start"] != TaskStatusDone {
		t.Fatalf("started slot = %#v, want its Worklist row", started)
	}
	if waiting.Started || waiting.Finished || waiting.Tasks["start"] != TaskStatusTodo || waiting.Tasks["weigh"] != TaskStatusUpcoming {
		t.Fatalf("not-started slot = %#v, want the first Task todo and the rest upcoming", waiting)
	}
	if got := eachStepSlots(ev, job, step, wlJob, op, &streamMembers{ev: ev, id: "T-none", each: members.each}); len(got) != 0 {
		t.Fatalf("a truck with no lots has no slots, got %#v", got)
	}
}

func TestEachStepSlotsSeedBoundBindsMemberAsInstance(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	_, ev, job, step, wlJob, members := slotsFixture(t, op, `$instance.id = "L-A2"`)
	job.SeedField = "lotId"
	for _, slot := range eachStepSlots(ev, job, step, wlJob, op, members) {
		if slot.ID == "L-A2" && slot.Tasks["start"] != TaskStatusTodo {
			t.Fatalf("seed-bound member L-A2 = %#v, want todo", slot)
		}
	}
	if statuses, _ := notStartedTaskStatuses(ev, job, wlJob, op, members.stream, "L-A3"); statuses["start"] != TaskStatusUpcoming {
		t.Fatalf("another member = %#v, want upcoming", statuses)
	}
}

package org

import (
	"testing"
	"time"
)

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

func standingFixtureCfg(t *testing.T) (OrgConfig, *exprDomain) {
	t.Helper()
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	cfg, ev, _, _, _, _ := slotsFixture(t, op, "true")
	return cfg, ev
}

func TestStandInstanceRepeatedJobIsFlaggedAndActNowCountsItOnce(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	cfg, ev := standingFixtureCfg(t)
	for _, step := range append([]StreamStep(nil), cfg.Stream.Steps...) {
		if step.Each != nil {
			cfg.Stream.Steps = append(cfg.Stream.Steps, step)
		}
	}
	st := standInstance(cfg, ev, op, "T-A")
	var repeats []bool
	for _, s := range st.steps {
		if s.step.Each != nil {
			repeats = append(repeats, s.repeat)
		}
	}
	if len(repeats) != 2 || repeats[0] || !repeats[1] {
		t.Fatalf("each steps repeat = %v, want [false true]", repeats)
	}
	got := mustActNow(t, cfg, ev.Domain, op)
	if len(got.Groups) != 1 || len(got.Groups[0].Cards) != 1 {
		t.Fatalf("groups = %#v", got.Groups)
	}
	for _, task := range got.Groups[0].Cards[0].ForYou {
		if task.Title == "Apri lotto" && task.Count != 1 {
			t.Fatalf("For you = %#v, want the repeated Job's todo counted once", got.Groups[0].Cards[0].ForYou)
		}
	}
}

func TestStandInstanceEachStepWithoutMembersIsOneVirtualSlotTheTimelineDoesNotPaint(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	cfg, _ := standingFixtureCfg(t)
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{{JobID: "intake", ID: "T-A", Label: "T-A"}}
	ev := configExprDomain(cfg, domain, time.Now())
	st := standInstance(cfg, ev, op, "T-A")
	var each stepStanding
	for _, s := range st.steps {
		if s.step.Each != nil {
			each = s
		}
	}
	if !each.virtual || len(each.slots) != 1 || each.slots[0].ID != "" || each.slots[0].Started {
		t.Fatalf("each step = %#v, want one virtual not-started slot", each)
	}
	for _, step := range ProjectStreamTimeline(cfg, domain, op, mustTimelineInstance(t, "T-A")).Steps {
		if step.JobID == each.step.Job && len(step.Rows) != 0 {
			t.Fatalf("timeline rows = %#v, want none for a virtual slot", step.Rows)
		}
	}
}

func TestStandInstanceOnceStepWithoutItsJobInstanceHasNoSlot(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	cfg, ev := standingFixtureCfg(t)
	st := standInstance(cfg, ev, op, "T-none")
	for _, s := range st.steps {
		if s.step.Each == nil && len(s.slots) != 0 {
			t.Fatalf("once step %q slots = %#v, want none", s.step.Job, s.slots)
		}
	}
}

func TestProjectStreamTimelineOnceStepWithoutItsJobInstanceKeepsItsTaskChrome(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	cfg, ev := standingFixtureCfg(t)
	for _, step := range ProjectStreamTimeline(cfg, ev.Domain, op, mustTimelineInstance(t, "T-none")).Steps {
		if step.Rows != nil {
			continue
		}
		if len(step.Tasks) == 0 {
			t.Fatalf("once step %q = %#v, want its Task chrome before its Job instance exists", step.JobID, step)
		}
	}
}

func TestMemberChip(t *testing.T) {
	todo := stepSlot{Started: true, Tasks: map[string]TaskStatus{"a": TaskStatusDone, "b": TaskStatusTodo}}
	cases := []struct {
		name      string
		slot      stepSlot
		roleBlind bool
		want      TaskStatus
	}{
		{"finished is done", stepSlot{Started: true, Finished: true, Tasks: todo.Tasks}, false, TaskStatusDone},
		{"a todo Task is todo", todo, false, TaskStatusTodo},
		{"RoleBlind skips todo", todo, true, TaskStatusActive},
		{"not started is upcoming", stepSlot{Tasks: map[string]TaskStatus{"a": TaskStatusUpcoming}}, false, TaskStatusUpcoming},
		{"started without todo is active", stepSlot{Started: true, Tasks: map[string]TaskStatus{"a": TaskStatusIdle}}, false, TaskStatusActive},
	}
	for _, c := range cases {
		if got := memberChip(c.slot, c.roleBlind); got != c.want {
			t.Errorf("%s: memberChip = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestStandingActNowRoleLessViewerHidden(t *testing.T) {
	st := instanceStanding{steps: []stepStanding{{
		step:  StreamStep{Job: "j"},
		wlJob: WorklistJob{TaskIDs: []string{"a"}, Tasks: []WorklistTask{{ID: "a", Roles: []string{"ops"}}}},
		slots: []stepSlot{{Started: true, Tasks: map[string]TaskStatus{"a": TaskStatusUpcoming}}},
	}}}
	if kind, tasks := st.actNow(OperatorIdentity{}); kind != "" || tasks != nil {
		t.Fatalf("role-less viewer = %q %#v, want hidden", kind, tasks)
	}
	if kind, _ := st.actNow(OperatorIdentity{Roles: []string{"ops"}}); kind != ActNowGroupLater {
		t.Fatalf("ops viewer = %q, want later", kind)
	}
	if kind, tasks := st.actNow(OperatorIdentity{RoleBlind: true}); kind != ActNowGroupOpen || tasks != nil {
		t.Fatalf("RoleBlind = %q %#v, want open without For you", kind, tasks)
	}
}

func TestActNowHint(t *testing.T) {
	if !actNowHint(TaskStatusTodo) || !actNowHint(TaskStatusActive) {
		t.Fatal("todo/active should expand")
	}
	for _, s := range []TaskStatus{"", TaskStatusUpcoming, TaskStatusIdle, TaskStatusDone} {
		if actNowHint(s) {
			t.Fatalf("%q should not expand", s)
		}
	}
}

func TestRollupStatus(t *testing.T) {
	if _, ok := rollupStatus(nil); ok {
		t.Fatal("empty must omit")
	}
	got, ok := rollupStatus([]TaskStatus{TaskStatusDone, TaskStatusTodo, TaskStatusUpcoming})
	if !ok || got != TaskStatusTodo {
		t.Fatalf("attention-first todo = %q ok=%v", got, ok)
	}
	got, ok = rollupStatus([]TaskStatus{TaskStatusUpcoming, TaskStatusActive})
	if !ok || got != TaskStatusActive {
		t.Fatalf("active over upcoming = %q ok=%v", got, ok)
	}
	got, ok = rollupStatus([]TaskStatus{TaskStatusDone, TaskStatusUpcoming})
	if !ok || got != TaskStatusUpcoming {
		t.Fatalf("upcoming over done = %q ok=%v", got, ok)
	}
	got, ok = rollupStatus([]TaskStatus{TaskStatusDone, TaskStatusIdle})
	if !ok || got != TaskStatusIdle {
		t.Fatalf("idle over done = %q ok=%v", got, ok)
	}
	got, ok = rollupStatus([]TaskStatus{TaskStatusUpcoming, TaskStatusIdle})
	if !ok || got != TaskStatusUpcoming {
		t.Fatalf("upcoming over idle = %q ok=%v", got, ok)
	}
	got, ok = rollupStatus([]TaskStatus{TaskStatusDone, TaskStatusDone})
	if !ok || got != TaskStatusDone {
		t.Fatalf("all done = %q ok=%v", got, ok)
	}
}

func TestTimelineNotStartedRowIsTodoOnlyWhenTheWorklistWouldOfferIt(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	for _, tc := range []struct {
		name  string
		shape func(*Job)
		want  TaskStatus
		offer int
	}{
		{"startsWhen holds", func(j *Job) {
			j.StartsWhen = &StartsWhen{Task: StartsWhenRef{JobID: "intake", TaskID: "arrive"}}
		}, TaskStatusTodo, 1},
		{"startsWhen does not hold", func(j *Job) {
			j.StartsWhen = &StartsWhen{Task: StartsWhenRef{JobID: "lot_processing", TaskID: "weigh"}}
		}, TaskStatusUpcoming, 0},
		{"non-repeatable Job already started", func(j *Job) { j.Repeatable = false }, TaskStatusUpcoming, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, ev, job, _, _, _ := slotsFixture(t, op, "true")
			job.SeedField, job.InstanceID = "lotId", ""
			tc.shape(&job)
			cfg.Jobs.Values["lot_processing"] = job

			wl, _ := worklistJobByID(ProjectWorklist(cfg, ev.Domain, op, "T-A"), "lot_processing")
			if len(wl.ProvisionalStarts) != tc.offer {
				t.Fatalf("offers = %#v, want %d", wl.ProvisionalStarts, tc.offer)
			}

			var got TaskStatus
			for _, step := range ProjectStreamTimeline(cfg, ev.Domain, op, mustTimelineInstance(t, "T-A")).Steps {
				for _, row := range step.Rows {
					if row.ID == "L-A2" {
						got = row.Tasks[0].State
					}
				}
			}
			if got != tc.want {
				t.Fatalf("L-A2 first Task = %q, want %q", got, tc.want)
			}
		})
	}
}

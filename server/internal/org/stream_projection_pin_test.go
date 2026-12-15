package org

import (
	"reflect"
	"testing"
)

// Pins the stream list, timeline and membership-filtered Worklist so that
// refactors of how expressions are bound cannot change what they project.
func pinDomain(t *testing.T) (OrgConfig, Domain) {
	t.Helper()
	done, active, cfg := benchTemplates(t)
	d := EmptyDomain()
	dFrom, aFrom := templateTruckID(done), templateTruckID(active)
	appendClone(&d, done, dFrom, "TD1", 1)
	appendClone(&d, done, dFrom, "TD2", 2)
	appendClone(&d, active, aFrom, "TA", 3)
	return cfg, d
}

func TestPinListStreamInstances(t *testing.T) {
	cfg, d := pinDomain(t)
	got := ListStreamInstances(cfg, d, FixtureAllRolesOp())
	steps := func(lotDone int) []StreamStepProgress {
		return []StreamStepProgress{{JobID: "intake", Done: 1, Total: 1}, {JobID: "lot_processing", Done: lotDone, Total: 3}}
	}
	want := []struct {
		ID     string
		Label  string
		Status string
		Steps  []StreamStepProgress
	}{
		{"TD1", "TD1", StreamInstanceDone, steps(3)},
		{"TD2", "TD2", StreamInstanceDone, steps(3)},
		{"TA", "TA", StreamInstanceActive, steps(0)},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d summaries want %d", len(got), len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.ID != w.ID || g.Label != w.Label || g.Status != w.Status || !reflect.DeepEqual(g.Steps, w.Steps) {
			t.Errorf("summary %d = %+v want %+v", i, g, w)
		}
	}
}

func TestPinProjectStreamTimelineActiveInstance(t *testing.T) {
	cfg, d := pinDomain(t)
	focus, err := TimelineInstance("TA")
	if err != nil {
		t.Fatal(err)
	}
	tl := ProjectStreamTimeline(cfg, d, FixtureAllRolesOp(), focus)

	type task struct {
		ID      string
		State   TaskStatus
		Blocked string
	}
	flat := func(ts []StreamTimelineTask) []task {
		out := make([]task, len(ts))
		for i, x := range ts {
			out[i] = task{x.ID, x.State, x.BlockedReason}
		}
		return out
	}
	if len(tl.Steps) != 2 {
		t.Fatalf("steps = %d want 2", len(tl.Steps))
	}
	intake := tl.Steps[0]
	wantIntake := []task{{"truckArrive", TaskStatusDone, ""}, {"register", TaskStatusDone, ""}, {"weightCheck", TaskStatusDone, ""}}
	if intake.JobID != "intake" || !reflect.DeepEqual(flat(intake.Tasks), wantIntake) {
		t.Errorf("intake step = %+v", intake)
	}

	lots := tl.Steps[1]
	if lots.JobID != "lot_processing" || len(lots.Rows) != 3 {
		t.Fatalf("lot_processing step = %+v", lots)
	}
	busy := "Linea occupata: lotto CO-TA (camion TA)"
	waiting := func(blocked string) []task {
		return []task{
			{"startLot", TaskStatusUpcoming, blocked}, {"weigh", TaskStatusUpcoming, ""}, {"markProgress", TaskStatusUpcoming, ""},
			{"containerReg", TaskStatusUpcoming, ""}, {"closeLot", TaskStatusUpcoming, ""}, {"lock", TaskStatusUpcoming, ""},
		}
	}
	wantRows := []struct {
		ID    string
		Label string
		Tasks []task
	}{
		{"CO-TA", "Lotto CO-TA", []task{
			{"startLot", TaskStatusDone, ""}, {"weigh", TaskStatusTodo, ""}, {"markProgress", TaskStatusTodo, ""},
			{"containerReg", TaskStatusTodo, ""}, {"closeLot", TaskStatusUpcoming, ""}, {"lock", TaskStatusUpcoming, ""},
		}},
		{"DA-TA", "Lotto DA-TA", waiting(busy)},
		{"DI-TA", "Lotto DI-TA", waiting(busy)},
	}
	for i, w := range wantRows {
		r := lots.Rows[i]
		if r.ID != w.ID || r.Label != w.Label || r.Finished || !reflect.DeepEqual(flat(r.Tasks), w.Tasks) {
			t.Errorf("row %d = %+v\nwant %+v", i, r, w)
		}
	}
}

func TestPinProjectWorklistMembers(t *testing.T) {
	cfg, d := pinDomain(t)
	op := FixtureAllRolesOp()
	want := map[string]map[string][]string{
		"TD1": {"intake": {"TD1"}, "lot_processing": {"CO-TD1", "DA-TD1", "DI-TD1"}},
		"TA":  {"intake": {"TA"}, "lot_processing": {"CO-TA"}},
	}
	for streamID, jobs := range want {
		wl := ProjectWorklist(cfg, d, op, streamID)
		for jobID, ids := range jobs {
			wlJob, ok := worklistJobByID(wl, jobID)
			if !ok {
				t.Fatalf("%s: job %s missing", streamID, jobID)
			}
			got := []string{}
			for _, in := range wlJob.Instances {
				got = append(got, in.ID)
			}
			if !reflect.DeepEqual(got, ids) {
				t.Errorf("%s/%s instances = %v want %v", streamID, jobID, got, ids)
			}
		}
	}
}

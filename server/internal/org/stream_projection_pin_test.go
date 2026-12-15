package org

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"
)

// Pins the stream list, timeline and membership-filtered Worklist so that
// refactors of how expressions are bound cannot change what they project.
func pinDomain(t *testing.T) (OrgConfig, Domain) {
	t.Helper()
	// The finished template has closed, so it is no longer in the Open Domain
	// benchTemplates returns. The pin still projects that history by address.
	_, active, cfg := benchTemplates(t)
	done := finishedTruckDomain(t)
	d := EmptyDomain()
	dFrom, aFrom := templateTruckID(done), templateTruckID(active)
	appendClone(&d, done, dFrom, "TD1", 1)
	appendClone(&d, done, dFrom, "TD2", 2)
	appendClone(&d, active, aFrom, "TA", 3)
	return cfg, d
}

// finishedTruckDomain is one truck taken through weightCheck and every lot's
// lock, read back by instance. One pallet per lot is enough for the pin.
func finishedTruckDomain(t *testing.T) Domain {
	t.Helper()
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	if _, err := SeedFixtureConfigStore(configs); err != nil {
		t.Fatal(err)
	}
	truck := finishFeragameTruck(t, domains, configs)
	owned, err := domains.GetInstance(context.Background(), FeragameScope(), truck)
	if err != nil {
		t.Fatal(err)
	}
	return owned
}

// finishFeragameTruck locks one truck end-to-end; GetOpen drops it afterward.
func finishFeragameTruck(t *testing.T, domains *MemoryDomainStore, configs *MemoryConfigStore) string {
	t.Helper()
	scope := FeragameScope()
	c := &TaskCommitter{
		Domains: domains, Configs: configs, Authorizer: AllowAllAuthorizer{},
		DPPs: NewMemoryDPPStore(),
		Now:  func() time.Time { return time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC) },
	}
	admin := OperatorIdentity{UserID: "u-admin", Org: "feragame", Roles: []string{"administration"}}
	logi := OperatorIdentity{UserID: "u-logi", Org: "feragame", Roles: []string{"logistic"}}
	line := OperatorIdentity{UserID: "u-line", Org: "feragame", Roles: []string{"line"}}
	truck := benchCommit(t, c, scope, admin, CommitRequest{
		TaskPath: "intake/truckArrive", Value: map[string]any{"truckWeight": 1000.0}, Mint: startingNewMint(),
	}).JobInstanceID
	clients := []string{"CO", "DA", "DI"}
	lots := make([]string, len(clients))
	for i, client := range clients {
		benchCommit(t, c, scope, admin, CommitRequest{
			TaskPath: "intake/register", JobInstanceID: truck,
			Value: seedLotRegisterValue(client, fmt.Sprintf("FIR-%d", i), 1, 900-float64(i)*100),
		})
		open, err := domains.GetOpen(context.Background(), scope)
		if err != nil {
			t.Fatal(err)
		}
		for id, facts := range open.Kind("lot") {
			if facts["client"] == client && facts["truckId"] == truck {
				lots[i] = id
			}
		}
		if lots[i] == "" {
			t.Fatalf("lot for %s missing", client)
		}
	}
	benchCommit(t, c, scope, admin, CommitRequest{TaskPath: "intake/weightCheck", JobInstanceID: truck, Value: map[string]any{}})
	for _, lot := range lots {
		benchCommit(t, c, scope, logi, CommitRequest{
			TaskPath: "lot_processing/startLot", Value: map[string]any{"lotId": lot},
			Mint: startingNewMint(), StreamInstanceID: truck,
		})
		id := lot + ".1"
		benchCommit(t, c, scope, logi, CommitRequest{
			TaskPath: "lot_processing/weigh", JobInstanceID: lot, Value: weighValue(id, 11),
		})
		benchCommit(t, c, scope, line, CommitRequest{
			TaskPath: "lot_processing/markProgress", JobInstanceID: lot,
			Value: map[string]any{"progress": map[string]any{id: "done"}},
		})
		benchCommit(t, c, scope, logi, CommitRequest{
			TaskPath: "lot_processing/containerReg", JobInstanceID: lot,
			Value: map[string]any{"material": "polvereDiVetro", "weight": 10.0},
		})
		benchCommit(t, c, scope, logi, CommitRequest{TaskPath: "lot_processing/closeLot", JobInstanceID: lot, Value: map[string]any{}})
		benchCommit(t, c, scope, admin, CommitRequest{TaskPath: "lot_processing/lock", JobInstanceID: lot, Value: map[string]any{"ack": true}})
	}
	return truck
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

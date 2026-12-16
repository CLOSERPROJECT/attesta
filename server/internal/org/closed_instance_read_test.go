package org

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// stampInstanceClosed stamps what the Commit that finishes Org stream instance
// streamID will stamp: its member Job instances and the entities their
// Submissions minted. It stands in for closing so the reads can be tested alone.
func stampInstanceClosed(t *testing.T, domains DomainStore, cfg OrgConfig, streamID string) {
	t.Helper()
	at := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	if _, _, err := domains.Update(t.Context(), FeragameScope(), func(d Domain) (Domain, error) {
		members := resolveStreamMembers(cfg, configExprDomain(cfg, d, at), streamID)
		owned := map[jobKey]bool{}
		for i, inst := range d.JobInstances {
			if members.has(inst.JobID, inst.ID) {
				d.JobInstances[i].Closing = Closing{Instance: streamID, At: at}
				owned[inst.key()] = true
			}
		}
		for _, sub := range d.Submissions {
			if !owned[jobKey{sub.JobID, sub.JobInstanceID}] {
				continue
			}
			for _, touch := range sub.EntitiesTouched {
				if touch.Op == "mint" {
					setEntityClosing(&d, touch.Entity, touch.ID, Closing{Instance: streamID, At: at})
				}
			}
		}
		return d, nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestReadStreamInstanceDomain(t *testing.T) {
	c, domains, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	truckA := commitTruckArrive(t, c)
	truckB := commitTruckArrive(t, c)
	scope := FeragameScope()

	open, err := ReadStreamInstanceDomain(t.Context(), domains, cfg, scope, truckA)
	if err != nil || len(open.Kind("truck")) != 2 {
		t.Fatalf("open instance = %#v err=%v, want the Open Domain", open.Kind("truck"), err)
	}

	stampInstanceClosed(t, domains, cfg, truckA)
	got, err := ReadStreamInstanceDomain(t.Context(), domains, cfg, scope, truckA)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Kind("truck")) != 1 || got.Kind("truck")[truckA] == nil || len(got.Submissions) != 1 {
		t.Fatalf("closed instance = %#v, want only truck A's records", got)
	}
	if rest, err := domains.GetOpen(t.Context(), scope); err != nil || len(rest.Kind("truck")) != 1 || rest.Kind("truck")[truckB] == nil {
		t.Fatalf("open read = %#v err=%v, want only truck B", rest.Kind("truck"), err)
	}

	if _, err := ReadStreamInstanceDomain(t.Context(), domains, cfg, scope, "no-such"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown instance = %v, want ErrNotFound", err)
	}
	if _, err := ReadStreamInstanceDomain(t.Context(), NewMemoryDomainStore(), cfg, scope, truckA); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty store = %v, want ErrNotFound", err)
	}
	boom := errors.New("boom")
	if _, err := ReadStreamInstanceDomain(t.Context(), &errDomainStore{err: boom}, cfg, scope, truckA); !errors.Is(err, boom) {
		t.Fatalf("store error = %v, want it returned", err)
	}
}

func TestLoadForStreamInstanceClosedUsesOwnedDomain(t *testing.T) {
	c, domains, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	truckA := commitTruckArrive(t, c)
	truckB := commitTruckArrive(t, c)
	op := FixtureAllRolesOp()
	scope := FeragameScope()

	openLoad, err := loader.LoadForStreamInstance(t.Context(), scope, op, truckA)
	if err != nil {
		t.Fatal(err)
	}
	if len(openLoad.Domain.Kind("truck")) != 2 || openLoad.Domain.Kind("truck")[truckA] == nil {
		t.Fatalf("open Load Domain = %#v, want Open with both trucks", openLoad.Domain.Kind("truck"))
	}
	intake, ok := worklistJobByID(openLoad.Worklist, "intake")
	if !ok {
		t.Fatal("missing intake on open Load")
	}
	if _, ok := worklistInstance(intake, truckA); !ok {
		t.Fatalf("open Load worklist missing truck A")
	}

	stampInstanceClosed(t, domains, cfg, truckA)

	closedLoad, err := loader.LoadForStreamInstance(t.Context(), scope, op, truckA)
	if err != nil {
		t.Fatal(err)
	}
	if len(closedLoad.Domain.Kind("truck")) != 1 || closedLoad.Domain.Kind("truck")[truckA] == nil {
		t.Fatalf("closed Load Domain = %#v, want owned truck A only", closedLoad.Domain.Kind("truck"))
	}
	if open, err := domains.GetOpen(t.Context(), scope); err != nil || open.Kind("truck")[truckA] != nil {
		t.Fatalf("Open still has truck A = %#v err=%v", open.Kind("truck"), err)
	}
	intake, ok = worklistJobByID(closedLoad.Worklist, "intake")
	if !ok {
		t.Fatal("missing intake on closed Load")
	}
	inst, ok := worklistInstance(intake, truckA)
	if !ok {
		t.Fatal("closed Load worklist missing truck A (would be empty if Open-only)")
	}
	if inst.Tasks["truckArrive"] != TaskStatusDone {
		t.Fatalf("truckArrive on closed Load = %q, want done", inst.Tasks["truckArrive"])
	}

	stillOpen, err := loader.LoadForStreamInstance(t.Context(), scope, op, truckB)
	if err != nil {
		t.Fatal(err)
	}
	if stillOpen.Domain.Kind("truck")[truckB] == nil || stillOpen.Domain.Kind("truck")[truckA] != nil {
		t.Fatalf("open truck B Load Domain = %#v, want Open without A", stillOpen.Domain.Kind("truck"))
	}

	if _, err := loader.LoadForStreamInstance(t.Context(), scope, op, "no-such"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown instance Load = %v, want ErrNotFound", err)
	}
}

func TestHTTPReadsOfAClosedInstanceByAddress(t *testing.T) {
	c, domains, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	c.DPPs = NewMemoryDPPStore()
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	loadA, _ := seedFullyProcessedLoad(t, c)
	stored, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	truckA, _ := stored.Kind("lot")[loadA]["truckId"].(string)
	if _, err := c.Commit(t.Context(), FeragameScope(), adminOp(), CommitRequest{
		TaskPath: "lot_processing/lock", JobInstanceID: loadA,
		Value: map[string]any{"ack": true}, StreamInstanceID: truckA,
	}); err != nil {
		t.Fatal(err)
	}
	truckB := commitTruckArrive(t, c)
	stampInstanceClosed(t, domains, cfg, truckA)

	api := &API{
		DomainLoader: loader, DPPs: c.DPPs,
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) { return adminOp(), true },
	}
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	rec := get("/api/org/timeline?stream=pv-recovery&instance=" + truckA)
	if rec.Code != http.StatusOK {
		t.Fatalf("timeline = %d %s", rec.Code, rec.Body.String())
	}
	var view TimelineView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.Revision == 0 || len(view.Steps) == 0 {
		t.Fatalf("timeline view = %#v", view)
	}

	rec = get("/api/org/passports?stream=pv-recovery&instance=" + truckA)
	var passports InstancePassportsView
	if err := json.Unmarshal(rec.Body.Bytes(), &passports); err != nil || rec.Code != http.StatusOK || len(passports.Passports) != 1 {
		t.Fatalf("passports = %d %s", rec.Code, rec.Body.String())
	}

	rec = get("/api/org/task-recap?stream=pv-recovery&instance=" + truckA + "&jobId=intake&taskId=truckArrive&jobInstanceId=" + truckA)
	if rec.Code != http.StatusOK {
		t.Fatalf("recap = %d %s", rec.Code, rec.Body.String())
	}

	rec = get("/api/org/domain?stream=pv-recovery&instance=" + truckA)
	if rec.Code != http.StatusOK {
		t.Fatalf("closed load = %d %s", rec.Code, rec.Body.String())
	}
	var closedWire map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &closedWire); err != nil {
		t.Fatal(err)
	}
	if rev, _ := closedWire["revision"].(float64); rev == 0 {
		t.Fatalf("closed load revision = %#v", closedWire["revision"])
	}
	wl, _ := closedWire["worklist"].(map[string]any)
	jobs, _ := wl["jobs"].([]any)
	var foundIntake bool
	for _, raw := range jobs {
		job, _ := raw.(map[string]any)
		if job["jobId"] != "intake" {
			continue
		}
		foundIntake = true
		insts, _ := job["instances"].([]any)
		var foundA bool
		for _, iraw := range insts {
			inst, _ := iraw.(map[string]any)
			if inst["id"] == truckA {
				foundA = true
				tasks, _ := inst["tasks"].(map[string]any)
				if tasks["truckArrive"] != string(TaskStatusDone) {
					t.Fatalf("closed load truckArrive = %#v, want done", tasks["truckArrive"])
				}
			}
		}
		if !foundA {
			t.Fatal("closed HTTP load worklist missing truck A (Open-only would omit it)")
		}
	}
	if !foundIntake {
		t.Fatalf("closed HTTP load missing intake job; jobs=%#v", jobs)
	}

	// Truck B is open: its timeline reads the Open Domain, and A's recap address is not B's.
	if rec = get("/api/org/timeline?stream=pv-recovery&instance=" + truckB); rec.Code != http.StatusOK {
		t.Fatalf("open timeline = %d", rec.Code)
	}
	if rec = get("/api/org/domain?stream=pv-recovery&instance=" + truckB); rec.Code != http.StatusOK {
		t.Fatalf("open load = %d %s", rec.Code, rec.Body.String())
	}
	if rec = get("/api/org/timeline?stream=pv-recovery&instance=no-such"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown timeline = %d, want 404", rec.Code)
	}
	if rec = get("/api/org/task-recap?stream=pv-recovery&instance=" + truckB + "&jobId=intake&taskId=truckArrive&jobInstanceId=" + truckA); rec.Code != http.StatusNotFound {
		t.Fatalf("another instance's recap = %d, want 404", rec.Code)
	}
}

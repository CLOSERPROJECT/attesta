package org

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// plantProcessThroughCloseLot leaves the lot fullyProcessed and unlocked.
// incomplete mints a container whose openWhile can outlive the truck.
func plantProcessThroughCloseLot(t *testing.T, c *TaskCommitter, loadID string, incomplete bool) {
	t.Helper()
	plantCommitStartLot(t, c, loadID)
	plantCommitWeigh(t, c, loadID, loadID+".1", 11)
	plantCommitWeigh(t, c, loadID, loadID+".2", 22)
	commitMarkProgressAllDone(t, c, loadID, loadID)
	commitContainerReg(t, c, loadID, containerRegValue("polvereDiVetro", 50, incomplete))
	commitCloseLot(t, c, loadID)
}

func plantCommitLock(t *testing.T, c *TaskCommitter, loadID string) CommitResult {
	t.Helper()
	result, err := c.Commit(t.Context(), FeragameScope(), adminOp(), CommitRequest{
		TaskPath: "lot_processing/lock", JobInstanceID: loadID, Value: map[string]any{"ack": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func intakeIsClosed(t *testing.T, domains DomainStore, truckID string) bool {
	t.Helper()
	open, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	for _, inst := range open.JobInstances {
		if inst.JobID == "intake" && inst.ID == truckID {
			return false
		}
	}
	owned, err := domains.GetInstance(t.Context(), FeragameScope(), truckID)
	if err != nil {
		t.Fatal(err)
	}
	for _, inst := range owned.JobInstances {
		if inst.JobID == "intake" && inst.ID == truckID {
			return inst.Closing.Closed() && inst.Closing.Instance == truckID
		}
	}
	t.Fatalf("truck %s is in neither the Open Domain nor its instance", truckID)
	return false
}

func TestFeragameTruckClosesOnTheLaterOfWeightCheckAndLock(t *testing.T) {
	t.Run("weightCheck then lock", func(t *testing.T) {
		c, domains, _ := testTaskCommitter(t, AllowAllAuthorizer{})
		c.DPPs = NewMemoryDPPStore()
		truckID, loadID := plantIntakeOneLot(t, c)
		plantProcessThroughCloseLot(t, c, loadID, false)
		if intakeIsClosed(t, domains, truckID) {
			t.Fatal("closed on closeLot")
		}
		plantCommitWeightCheck(t, c, truckID)
		if intakeIsClosed(t, domains, truckID) {
			t.Fatal("closed on weightCheck, one Commit before the lock")
		}
		locked := plantCommitLock(t, c, loadID)
		if !intakeIsClosed(t, domains, truckID) {
			t.Fatal("lock should close the truck")
		}
		if locked.Domain.Kind("lot")[loadID]["issued"] != true || locked.Domain.Kind("lot")[loadID]["locked"] != true {
			t.Fatalf("closing lock lot = %#v", locked.Domain.Kind("lot")[loadID])
		}
		stamp, ok := jobClosing(locked.Domain, "intake", truckID)
		if !ok || !stamp.Closed() || stamp.Instance != truckID {
			t.Fatalf("lock result intake closing = %+v ok=%v, want the same write", stamp, ok)
		}
		if _, err := c.DPPs.Get(t.Context(), FeragameScope(), loadID); err != nil {
			t.Fatalf("passport on the closing lock: %v", err)
		}
	})

	t.Run("lock then weightCheck", func(t *testing.T) {
		c, domains, _ := testTaskCommitter(t, AllowAllAuthorizer{})
		c.DPPs = NewMemoryDPPStore()
		truckID, loadID := plantIntakeOneLot(t, c)
		plantProcessThroughCloseLot(t, c, loadID, false)
		plantCommitLock(t, c, loadID)
		if intakeIsClosed(t, domains, truckID) {
			t.Fatal("closed on lock, one Commit before weightCheck")
		}
		open, err := domains.GetOpen(t.Context(), FeragameScope())
		if err != nil {
			t.Fatal(err)
		}
		// The lot's own Tasks are finished; the truck is not, so nothing is stamped yet.
		stamp, ok := jobClosing(open, "lot_processing", loadID)
		if !ok || stamp != (Closing{}) {
			t.Fatalf("lot instance while the truck is open = %+v ok=%v", stamp, ok)
		}
		if _, err := c.DPPs.Get(t.Context(), FeragameScope(), loadID); err != nil {
			t.Fatalf("passport on the earlier lock: %v", err)
		}
		plantCommitWeightCheck(t, c, truckID)
		if !intakeIsClosed(t, domains, truckID) {
			t.Fatal("weightCheck should close the truck")
		}
	})
}

func TestFeragameCarriedContainerAndClosedTruckReads(t *testing.T) {
	c, domains, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	c.DPPs = NewMemoryDPPStore()
	truckA, loadA := plantIntakeOneLot(t, c)
	reg := commitContainerRegAfterClosePath(t, c, loadA)
	var contID string
	for id, facts := range reg.Domain.Kind("container") {
		if facts["incomplete"] == true {
			contID = id
		}
	}
	if contID == "" {
		t.Fatal("expected an incomplete container")
	}
	plantCommitWeightCheck(t, c, truckA)
	plantCommitLock(t, c, loadA)
	if !intakeIsClosed(t, domains, truckA) {
		t.Fatal("truck A should be closed")
	}

	open, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	carried := open.EntityMeta["container"][contID].Closing
	if open.Kind("container")[contID]["incomplete"] != true || carried.Instance != truckA || carried.Closed() {
		t.Fatalf("carried container = %#v closing=%+v", open.Kind("container")[contID], carried)
	}
	if open.Kind("lot")[loadA] != nil {
		t.Fatal("truck A's lot must leave the Open Domain with the truck")
	}

	truckB, loadB := plantIntakeOneLot(t, c)
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	open, err = domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	n, ok := countLots(t, cfg, open)
	if !ok || n != 1 || open.Kind("lot")[loadB] == nil || open.Kind("lot")[loadA] != nil {
		t.Fatalf("$count($domain.lot.*) = %d ok=%v lots=%v, want only %s", n, ok, open.Kind("lot"), loadB)
	}

	plantCommitStartLot(t, c, loadB)
	continued := commitContainerReg(t, c, loadB, map[string]any{
		"material":             "polvereDiVetro",
		"weight":               120.0,
		"continuesContainerId": contID,
	})
	if continued.Domain.Kind("container")[contID]["incomplete"] != false {
		t.Fatalf("continued container = %#v", continued.Domain.Kind("container")[contID])
	}
	open, err = domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if open.Kind("container")[contID] != nil {
		t.Fatal("container still in GetOpen after openWhile went false")
	}
	if n, ok = countLots(t, cfg, open); !ok || n != 1 {
		t.Fatalf("lot count after continuation = %d ok=%v, want only truck B", n, ok)
	}
	owned, err := domains.GetInstance(t.Context(), FeragameScope(), truckA)
	if err != nil {
		t.Fatal(err)
	}
	got := owned.EntityMeta["container"][contID].Closing
	if owned.Kind("container")[contID] == nil || got.Instance != truckA || !got.Closed() {
		t.Fatalf("GetInstance(A) container = %#v closing=%+v", owned.Kind("container")[contID], got)
	}

	// /my lists anchor instances of the Open Domain, so a closed truck drops off.
	list := ListStreamInstances(cfg, open, adminOp())
	if len(list) != 1 || list[0].ID != truckB {
		t.Fatalf("/my instances = %#v, want only %s", list, truckB)
	}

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
	assertTimelineTasksDone(t, view)

	rec = get("/api/org/passports?stream=pv-recovery&instance=" + truckA)
	var passports InstancePassportsView
	if err := json.Unmarshal(rec.Body.Bytes(), &passports); err != nil || rec.Code != http.StatusOK || len(passports.Passports) != 1 {
		t.Fatalf("passports = %d %s", rec.Code, rec.Body.String())
	}
	if passports.Passports[0].SubjectID != loadA {
		t.Fatalf("passport subject = %#v, want %s", passports.Passports[0], loadA)
	}

	rec = get("/api/org/task-recap?stream=pv-recovery&instance=" + truckA + "&jobId=intake&taskId=truckArrive&jobInstanceId=" + truckA)
	if rec.Code != http.StatusOK {
		t.Fatalf("recap = %d %s", rec.Code, rec.Body.String())
	}
}

// commitContainerRegAfterClosePath weighs and marks the lot, then registers one
// incomplete container and closes the lot. The container is the carried one.
func commitContainerRegAfterClosePath(t *testing.T, c *TaskCommitter, loadID string) CommitResult {
	t.Helper()
	plantCommitStartLot(t, c, loadID)
	plantCommitWeigh(t, c, loadID, loadID+".1", 11)
	plantCommitWeigh(t, c, loadID, loadID+".2", 22)
	commitMarkProgressAllDone(t, c, loadID, loadID)
	reg := commitContainerReg(t, c, loadID, containerRegValue("polvereDiVetro", 50, true))
	commitCloseLot(t, c, loadID)
	return reg
}

func countLots(t *testing.T, cfg OrgConfig, d Domain) (int, bool) {
	t.Helper()
	got, err := evaluateExpr("$count($domain.lot.*)", nil, newExprDomain(d, cfg.Catalogs, "").bindings("", nil))
	if err != nil {
		t.Fatal(err)
	}
	return intFromAny(got)
}

func assertTimelineTasksDone(t *testing.T, view TimelineView) {
	t.Helper()
	if len(view.Steps) == 0 {
		t.Fatal("timeline has no steps")
	}
	n := 0
	check := func(where, status string) {
		t.Helper()
		n++
		if status != string(TaskStatusDone) {
			t.Fatalf("%s = %q, want done", where, status)
		}
	}
	for _, step := range view.Steps {
		for _, sub := range step.Substeps {
			check(step.StepID+"/"+sub.SubstepID, sub.Status)
		}
		for _, row := range step.Rows {
			if len(row.Substeps) == 0 {
				t.Fatalf("row %s has no tasks", row.ID)
			}
			for _, sub := range row.Substeps {
				check(row.ID+"/"+sub.SubstepID, sub.Status)
			}
		}
	}
	if n == 0 {
		t.Fatal("timeline has no tasks")
	}
}

func TestFeragameCommitsStampDeclaredRefs(t *testing.T) {
	c, domains, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	c.DPPs = NewMemoryDPPStore()
	truckID, loadID := plantIntakeOneLot(t, c)
	plantProcessThroughCloseLot(t, c, loadID, true)

	open, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	// closeLot patched the lot after register minted it; the ref survives.
	if got, want := open.EntityMeta["lot"][loadID].Refs, []string{refValue("truckId", truckID)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("lot refs = %#v, want %#v", got, want)
	}
	if got, want := open.EntityMeta["pallet"][loadID+".1"].Refs, []string{refValue("lotId", loadID)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("pallet refs = %#v, want %#v", got, want)
	}
	var containers int
	for id := range open.Kind("container") {
		containers++
		if got, want := open.EntityMeta["container"][id].Refs, []string{refValue("sourceLotId", loadID)}; !reflect.DeepEqual(got, want) {
			t.Fatalf("container %s refs = %#v, want %#v", id, got, want)
		}
	}
	if containers == 0 {
		t.Fatal("containerReg minted no container")
	}

	got, _, err := domains.ListEntitiesByRef(t.Context(), FeragameScope(), "pallet", "lotId", []string{loadID})
	if err != nil || len(got) != 2 {
		t.Fatalf("pallets by lotId = %#v err=%v, want the two weighed pallets", got, err)
	}
}

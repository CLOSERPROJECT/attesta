package org

import (
	"context"
	"strings"
	"testing"
)

// readyWhenOnlyAuthorizer proves Domain readyWhen alone (SequenceOk ignored).
type readyWhenOnlyAuthorizer struct{}

func (readyWhenOnlyAuthorizer) AllowCommit(_ context.Context, q AuthorizeCommit) (bool, error) {
	if !q.ReadyWhenOk {
		return false, nil
	}
	if len(q.RolesAllowed) == 0 {
		return true, nil
	}
	for _, have := range q.Operator.Roles {
		for _, want := range q.RolesAllowed {
			if have != "" && have == want {
				return true, nil
			}
		}
	}
	return false, nil
}

func TestIntakeReadyWhenUsesTruckEntityDomain(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	intake := cfg.Jobs.Values["intake"].(Job)
	register, ok := TaskByID(intake.Tasks, "register")
	if !ok {
		t.Fatal("register missing")
	}
	weightCheck, ok := TaskByID(intake.Tasks, "weightCheck")
	if !ok {
		t.Fatal("weightCheck missing")
	}

	for _, task := range []TaskConfig{register, weightCheck} {
		rw, _ := task["readyWhen"].(string)
		if strings.Contains(rw, "submissions") {
			t.Fatalf("%s readyWhen must use truck entity Domain, not submissions: %q", task["id"], rw)
		}
	}
	regRW, _ := register["readyWhen"].(string)
	if !strings.Contains(regRW, "fullyUnloaded") {
		t.Fatalf("register readyWhen must gate on fullyUnloaded: %q", regRW)
	}
	regDW := doneWhenFromTask(taskPayload(register))
	if regDW != `$lookup($domain.truck, $instance.id).fullyUnloaded = true` {
		t.Fatalf("register doneWhen = %#v, want truck fullyUnloaded", regDW)
	}
	wcRW, _ := weightCheck["readyWhen"].(string)
	if !strings.Contains(wcRW, "lot") {
		t.Fatalf("weightCheck readyWhen must keep ≥1 lot clause: %q", wcRW)
	}

	noTruck := EmptyDomain()
	noTruck.JobInstances = []JobInstance{{JobID: "intake", ID: "T1", Label: "T1"}}
	putKind(&noTruck, "lot", EntityMap{"L1": {"truckId": "T1", "netWeight": 100.0}})
	if readyWhenOkForCommit(newExprDomain(noTruck, cfg.Catalogs, ""), taskPayload(register), "T1") {
		t.Fatal("register readyWhen must fail closed without truck entity")
	}
	if readyWhenOkForCommit(newExprDomain(noTruck, cfg.Catalogs, ""), taskPayload(weightCheck), "T1") {
		t.Fatal("weightCheck readyWhen must fail closed without truck entity (even with lots)")
	}

	arrived := noTruck
	putKind(&arrived, "truck", EntityMap{"T1": {"truckWeight": 1000.0, "lastScaleReading": 1000.0}})
	if !readyWhenOkForCommit(newExprDomain(arrived, cfg.Catalogs, ""), taskPayload(register), "T1") {
		t.Fatal("register readyWhen must hold after truck mint (not fully unloaded)")
	}
	if !readyWhenOkForCommit(newExprDomain(arrived, cfg.Catalogs, ""), taskPayload(weightCheck), "T1") {
		t.Fatal("weightCheck readyWhen must hold after truck mint with ≥1 lot")
	}

	sealed := arrived
	putKind(&sealed, "truck", EntityMap{"T1": {"truckWeight": 1000.0, "lastScaleReading": 700.0, "fullyUnloaded": true}})
	if readyWhenOkForCommit(newExprDomain(sealed, cfg.Catalogs, ""), taskPayload(register), "T1") {
		t.Fatal("register readyWhen must fail once truck is fully unloaded")
	}
	okDone, err := evaluateDoneWhen(newExprDomain(sealed, cfg.Catalogs, ""), doneWhenFromTask(taskPayload(register)), "T1")
	if err != nil || !okDone {
		t.Fatalf("register doneWhen after fullyUnloaded = %v, %v, want true", okDone, err)
	}
}

func TestCommitRegisterDeniedByReadyWhenBeforeArrive(t *testing.T) {
	c, domains, _ := testTaskCommitter(t, readyWhenOnlyAuthorizer{})
	admin := adminOp()
	cfg := mustActiveConfig(t, c)

	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{{JobID: "intake", ID: "T1", Label: "T1"}}
	// No truck entity yet — arrive mint has not run.
	if err := domains.Put(t.Context(), FeragameScope(), domain); err != nil {
		t.Fatal(err)
	}

	register, _ := TaskByID(cfg.Jobs.Values["intake"].(Job).Tasks, "register")
	if readyWhenOkForCommit(newExprDomain(domain, cfg.Catalogs, ""), taskPayload(register), "T1") {
		t.Fatal("precondition: register readyWhen must be false before truck mint")
	}

	_, err := c.Commit(t.Context(), FeragameScope(), admin, CommitRequest{
		TaskPath:      "intake/register",
		JobInstanceID: "T1",
		Value:         registerLotValue(),
	})
	var ce *CommitError
	if err == nil || !asCommitError(err, &ce) || ce.Kind != "unauthorized" {
		t.Fatalf("register Commit before truckArrive must deny via readyWhen: %v", err)
	}

	_, err = c.Commit(t.Context(), FeragameScope(), admin, CommitRequest{
		TaskPath:      "intake/weightCheck",
		JobInstanceID: "T1",
		Value:         map[string]any{},
	})
	if err == nil || !asCommitError(err, &ce) || ce.Kind != "unauthorized" {
		t.Fatalf("weightCheck Commit before truckArrive must deny via readyWhen: %v", err)
	}
}

func TestLotProcessingChildrenReadyWhenCoverStartLot(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	lp := cfg.Jobs.Values["lot_processing"].(Job)

	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{{JobID: "lot_processing", ID: "L1", Label: "L1"}}
	putKind(&domain, "lot", EntityMap{"L1": map[string]any{"truckId": "T1", "status": "registered"}})
	putKind(&domain, "pallet", EntityMap{
		"L1.1": {"lotId": "L1"},
		"L1.2": {"lotId": "L1"},
	})

	for _, id := range []string{"weigh", "markProgress", "containerReg", "closeLot"} {
		task, ok := TaskByID(lp.Tasks, id)
		if !ok {
			t.Fatalf("missing %s", id)
		}
		rw, _ := task["readyWhen"].(string)
		if strings.Contains(rw, `taskId = "startLot"`) {
			t.Fatalf("%s readyWhen must use Domain lot status, not startLot Submission: %q", id, rw)
		}
		if !strings.Contains(rw, `status = "open"`) {
			t.Fatalf("%s readyWhen = %q, want open-lot Domain gate", id, rw)
		}
	}
	// weigh: seed-bound first pesa may open the lot when the truck line is free.
	weigh, _ := TaskByID(lp.Tasks, "weigh")
	if !readyWhenOkForCommit(newExprDomain(domain, cfg.Catalogs, ""), taskPayload(weigh), "L1") {
		t.Fatal("weigh readyWhen must hold for not-yet-open lot when line free (first pesa)")
	}
	for _, id := range []string{"markProgress", "containerReg", "closeLot"} {
		task, _ := TaskByID(lp.Tasks, id)
		if readyWhenOkForCommit(newExprDomain(domain, cfg.Catalogs, ""), taskPayload(task), "L1") {
			t.Fatalf("%s readyWhen must fail closed before the lot is open", id)
		}
	}

	open := domain
	putKind(&open, "lot", EntityMap{"L1": {"truckId": "T1", "status": "open"}})
	if !readyWhenOkForCommit(newExprDomain(open, cfg.Catalogs, ""), taskPayload(weigh), "L1") {
		t.Fatal("weigh readyWhen must hold once lot is open with unweighed pallets")
	}
}

func TestLotProcessingLockReadyWhenGatesOnFullyProcessedUnlocked(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	job := cfg.Jobs.Values["lot_processing"].(Job)
	lock, ok := TaskByID(job.Tasks, "lock")
	if !ok {
		t.Fatal("lock missing")
	}
	rw, _ := lock["readyWhen"].(string)
	if strings.Contains(rw, "select") || strings.Contains(rw, "submissions") {
		t.Fatalf("lock readyWhen = %q, must not gate on select Submission", rw)
	}
	if !strings.Contains(rw, "fullyProcessed") || !strings.Contains(rw, "locked") {
		t.Fatalf("lock readyWhen must keep Domain eligibility: %q", rw)
	}

	eligible := EmptyDomain()
	eligible.JobInstances = []JobInstance{{JobID: "lot_processing", ID: "L1", Label: "L1"}}
	putKind(&eligible, "lot", EntityMap{"L1": {"status": "fullyProcessed"}})
	if !readyWhenOkForCommit(newExprDomain(eligible, cfg.Catalogs, ""), taskPayload(lock), "L1") {
		t.Fatal("lock readyWhen must hold on fullyProcessed unlocked lot")
	}
	locked := eligible
	putKind(&locked, "lot", EntityMap{"L1": {"status": "fullyProcessed", "locked": true}})
	if readyWhenOkForCommit(newExprDomain(locked, cfg.Catalogs, ""), taskPayload(lock), "L1") {
		t.Fatal("lock readyWhen must fail when lot is locked")
	}
	open := eligible
	putKind(&open, "lot", EntityMap{"L1": {"status": "open"}})
	if readyWhenOkForCommit(newExprDomain(open, cfg.Catalogs, ""), taskPayload(lock), "L1") {
		t.Fatal("lock readyWhen must fail while lot is still open")
	}
}

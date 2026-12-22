package org

import (
	"strings"
	"testing"
)

// Parallel trucks on the pv-recovery stream: two intake trucks at once; line-busy
// is per truck, so truck B can first-weigh while truck A has an open lot.
func TestParallelTrucksIntakeAndLineBusyBlockedReason(t *testing.T) {
	c, _, _ := testTaskCommitter(t, readyWhenGateAuthorizer{})
	cfg := mustActiveConfig(t, c)
	admin := adminOp()
	logistic := OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic"}}

	truckA := plantCommitArrive(t, c)
	regA := plantCommitRegister(t, c, truckA, registerLotValue())
	lotA := firstLoadID(regA.Domain)
	if lotA == "" {
		t.Fatal("expected lot on truck A")
	}

	truckB, err := c.Commit(t.Context(), FeragameScope(), admin, CommitRequest{
		TaskPath: "intake/truckArrive",
		Value:    truckArriveValue(),
		Mint:     startingNewMint(),
	})
	if err != nil {
		t.Fatalf("second truckArrive while truck A still incomplete must allow: %v", err)
	}
	if truckB.JobInstanceID == "" || truckB.JobInstanceID == truckA {
		t.Fatalf("truck B id = %q, want distinct from %q", truckB.JobInstanceID, truckA)
	}

	lotBVal := registerLotValue()
	lotBVal["client"] = "DA"
	lotBVal["numeroFir"] = "FIR-B"
	lotBVal["truckWeightAfter"] = 800.0
	regB := plantCommitRegister(t, c, truckB.JobInstanceID, lotBVal)
	lotB := ""
	for id, lot := range regB.Domain.Kind("lot") {
		if tid, _ := lot["truckId"].(string); tid == truckB.JobInstanceID {
			lotB = id
			break
		}
	}
	if lotB == "" {
		t.Fatal("expected lot on truck B")
	}

	plantCommitWeightCheck(t, c, truckA)
	started := plantCommitFirstWeigh(t, c, lotA)
	if started.Domain.Kind("lot")[lotA]["status"] != "open" {
		t.Fatalf("lot A status = %#v, want open", started.Domain.Kind("lot")[lotA])
	}

	domain, err := c.Domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	intakeWL := ProjectWorklist(cfg, domain, admin, truckA)
	intakeA, ok := worklistJobByID(intakeWL, "intake")
	if !ok || len(intakeA.Instances) != 1 || intakeA.Instances[0].ID != truckA {
		t.Fatalf("truck A intake view = %#v", intakeA)
	}
	intakeBView := ProjectWorklist(cfg, domain, admin, truckB.JobInstanceID)
	intakeB, ok := worklistJobByID(intakeBView, "intake")
	if !ok || len(intakeB.Instances) != 1 || intakeB.Instances[0].ID != truckB.JobInstanceID {
		t.Fatalf("truck B intake view = %#v", intakeB)
	}

	tlFocus, err := TimelineInstance(truckB.JobInstanceID)
	if err != nil {
		t.Fatal(err)
	}
	tl := ProjectStreamTimeline(cfg, domain, logistic, tlFocus)
	for _, step := range tl.Steps {
		if step.JobID != "lot_processing" {
			continue
		}
		for _, row := range step.Rows {
			if row.ID != lotB {
				continue
			}
			if len(row.Tasks) == 0 || row.Tasks[0].ID != "weigh" {
				t.Fatalf("lot B timeline tasks = %#v", row.Tasks)
			}
			if row.Tasks[0].State == TaskStatusUpcoming {
				t.Fatalf("weigh start state = %q, want not upcoming (per-truck line-busy)", row.Tasks[0].State)
			}
			if row.Tasks[0].BlockedReason != "" {
				t.Fatalf("blockedReason = %q, want empty", row.Tasks[0].BlockedReason)
			}
		}
	}

	openedB, err := c.Commit(t.Context(), FeragameScope(), logistic, CommitRequest{
		TaskPath:         "lot_processing/weigh",
		Value:            weighValue((lotB)+".1", 11),
		Mint:             startingNewMint(),
		StreamInstanceID: truckB.JobInstanceID,
	})
	if err != nil {
		t.Fatalf("first weigh for truck B while A open must allow: %v", err)
	}
	if openedB.Domain.Kind("lot")[lotB]["status"] != "open" {
		t.Fatalf("lot B status = %#v, want open", openedB.Domain.Kind("lot")[lotB])
	}
}

func TestFeragameWeighScopesLineBusyOnStream(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	weigh, ok := TaskByID(lp.Tasks, "weigh")
	if !ok {
		t.Fatal("weigh missing")
	}
	rw, _ := weigh["readyWhen"].(string)
	if !strings.Contains(rw, `$referencing("lot", "truckId", $lot.truckId)`) {
		t.Fatalf("weigh.readyWhen = %q, want the lots of $lot.truckId (seed-bound)", rw)
	}
	br, _ := weigh["blockedReason"].(string)
	if !strings.Contains(br, "Linea occupata") || !strings.Contains(br, "camion") {
		t.Fatalf("weigh.blockedReason = %q, want Linea occupata naming lot and truck", br)
	}
	if !strings.Contains(br, "truckId = $stream.id") {
		t.Fatalf("weigh.blockedReason = %q, want truckId = $stream.id sift", br)
	}
	arrive, ok := TaskByID(cfg.Jobs.Values["intake"].(Job).Tasks, "truckArrive")
	if !ok {
		t.Fatal("truckArrive missing")
	}
	if _, has := arrive["readyWhen"]; has {
		t.Fatalf("truckArrive must drop serialising readyWhen, got %#v", arrive["readyWhen"])
	}
	register, _ := TaskByID(cfg.Jobs.Values["intake"].(Job).Tasks, "register")
	httpOps, _ := register["onSubmit"].(map[string]any)
	rawHTTP, _ := httpOps["http"].([]any)
	foundQR := false
	for _, raw := range rawHTTP {
		op, _ := raw.(map[string]any)
		body, _ := op["body"].(string)
		if strings.Contains(body, "$qrEndpoint") {
			foundQR = true
			break
		}
	}
	if !foundQR {
		t.Fatal("register onSubmit.http label body must keep $qrEndpoint")
	}
}

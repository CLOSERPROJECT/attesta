package org

import (
	"strings"
	"testing"
)

func TestFixtureMarkProgressReadsOpenLotPallets(t *testing.T) {
	lp := lotProcessingJob(t)
	task, ok := TaskByID(lp.Tasks, "markProgress")
	if !ok {
		t.Fatalf("markProgress leaf = %#v", task)
	}
	dyn := task["dynamicProperties"].(map[string]any)
	progress := dyn["progress"].(map[string]any)
	if progress["read"] != "rows" {
		t.Fatalf("progress.read = %#v", progress["read"])
	}
	reads := task["reads"].(map[string]any)
	rows := reads["rows"].(map[string]any)
	where, _ := rows["where"].(string)
	if !strings.Contains(where, "$exists(weight)") {
		t.Fatalf("markProgress reads must require weight: %q", where)
	}
	if !strings.Contains(where, "$not(progress = 'done')") {
		t.Fatalf("markProgress reads must exclude progress=done: %q", where)
	}
}

func TestCommitMarkProgressPatchesPallets(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	loadID, lotID := seedLotReadyAfterWeigh(t, c)

	result := commitMarkProgress(t, c, lotID, map[string]any{
		loadID + ".1": "done",
		loadID + ".2": "partial",
	})
	if result.Domain.Kind("pallet")[loadID+".1"]["progress"] != "done" {
		t.Fatalf("pallet .1 = %#v", result.Domain.Kind("pallet")[loadID+".1"])
	}
	if result.Domain.Kind("pallet")[loadID+".2"]["progress"] != "partial" {
		t.Fatalf("pallet .2 = %#v", result.Domain.Kind("pallet")[loadID+".2"])
	}
	rows := markProgressRowIDs(result.Domain, loadID)
	if len(rows) != 1 || rows[0] != loadID+".2" {
		t.Fatalf("rows after batch = %#v", rows)
	}
}

func TestCommitMarkProgressDeniesUnweighedPallets(t *testing.T) {
	c, domains, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	_, loadID, _ := commitIntakeThroughLotsClosed(t, c)
	_ = commitFirstWeigh(t, c, loadID) // weighs .1 only; .2 still unweighed

	cfg := mustActiveConfig(t, c)
	wl := projectWorklistUnfiltered(cfg, mustDomain(t, c), adminOp())
	inst, _ := worklistInstance(worklistMustJob(t, wl, "lot_processing"), loadID)
	if inst.Tasks["markProgress"] != TaskStatusTodo {
		t.Fatalf("markProgress after first pesa = %q, want todo", inst.Tasks["markProgress"])
	}
	if rows := markProgressRowIDs(mustDomain(t, c), loadID); len(rows) != 1 || rows[0] != loadID+".1" {
		t.Fatalf("weighed rows = %#v, want only .1", rows)
	}

	before, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	// Client must not progress an unweighed pallet (.2).
	_, err = c.Commit(t.Context(), FeragameScope(), adminOp(), CommitRequest{
		TaskPath:      "lot_processing/markProgress",
		JobInstanceID: loadID,
		Value: map[string]any{
			"progress": map[string]any{
				loadID + ".1": "partial",
				loadID + ".2": "partial",
			},
		},
	})
	var ce *Refusal
	if err == nil || !asRefusal(err, &ce) || ce.Code != CodeSchema || ce.Fields[0].Params["additionalProperty"] != loadID+".2" {
		t.Fatalf("unweighed markProgress err = %v", err)
	}

	domain, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if len(domain.Submissions) != len(before.Submissions) {
		t.Fatal("unweighed markProgress must not append Submission")
	}
	if _, has := domain.Kind("pallet")[loadID+".1"]["progress"]; has {
		t.Fatalf("unweighed pallet must not gain progress; got %#v", domain.Kind("pallet")[loadID+".1"])
	}

	weighted := mustDomain(t, c)
	rows := markProgressRowIDs(weighted, loadID)
	if len(rows) != 1 || rows[0] != loadID+".1" {
		t.Fatalf("rows after one weigh = %#v, want only %s.1", rows, loadID)
	}
	afterWeigh := projectWorklistUnfiltered(cfg, weighted, adminOp())
	inst, _ = worklistInstance(worklistMustJob(t, afterWeigh, "lot_processing"), loadID)
	if inst.Tasks["markProgress"] != TaskStatusTodo {
		t.Fatalf("markProgress after one weigh = %q, want todo", inst.Tasks["markProgress"])
	}
	result := commitMarkProgress(t, c, loadID, map[string]any{
		loadID + ".1": "partial",
	})
	if result.Domain.Kind("pallet")[loadID+".1"]["progress"] != "partial" {
		t.Fatalf("weighted pallet progress = %#v", result.Domain.Kind("pallet")[loadID+".1"])
	}
	if _, has := result.Domain.Kind("pallet")[loadID+".2"]["progress"]; has {
		t.Fatalf("unweighed sibling must stay without progress; got %#v", result.Domain.Kind("pallet")[loadID+".2"])
	}
}

func TestCommitMarkProgressRejectsEmptyBatch(t *testing.T) {
	c, domains, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	_, lotID := seedLotReadyAfterWeigh(t, c)
	before, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}

	_, err = c.Commit(t.Context(), FeragameScope(), adminOp(), CommitRequest{
		TaskPath:      "lot_processing/markProgress",
		JobInstanceID: lotID,
		Value:         map[string]any{"progress": map[string]any{}},
	})
	var ce *Refusal
	if err == nil || !asRefusal(err, &ce) || ce.Code != CodeNothingToSubmit {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(ce.Message, "nothing to submit") {
		t.Fatalf("message = %q", ce.Message)
	}

	domain, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if len(domain.Submissions) != len(before.Submissions) {
		t.Fatal("empty some batch must not append Submission")
	}
}

func TestCommitMarkProgressAllowsMultiple(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	loadID, lotID := seedLotReadyAfterWeigh(t, c)

	_ = commitMarkProgress(t, c, lotID, map[string]any{
		loadID + ".1": "partial",
		loadID + ".2": "partial",
	})
	second := commitMarkProgress(t, c, lotID, map[string]any{
		loadID + ".1": "done",
		loadID + ".2": "done",
	})
	var marks int
	for _, s := range second.Domain.Submissions {
		if s.JobID == "lot_processing" && s.TaskID == "markProgress" && s.JobInstanceID == lotID {
			marks++
		}
	}
	if marks != 2 {
		t.Fatalf("markProgress submissions = %d, want 2", marks)
	}
	wl := projectWorklistUnfiltered(mustActiveConfig(t, c), second.Domain, adminOp())
	inst, ok := worklistInstance(worklistMustJob(t, wl, "lot_processing"), lotID)
	if !ok {
		t.Fatal("missing lot_processing instance")
	}
	if inst.Tasks["markProgress"] != TaskStatusDone {
		t.Fatalf("markProgress after all done = %q, want done (set-form doneWhen)", inst.Tasks["markProgress"])
	}
}

func TestFixtureMarkProgressAdditionalPropertiesIsCellMap(t *testing.T) {
	task, _ := TaskByID(lotProcessingJob(t).Tasks, "markProgress")
	add := additionalPropertiesSchema(map[string]any(task), "progress")
	if !additionalPropertiesIsCellMap(add) {
		t.Fatalf("additionalPropertiesIsCellMap = false; schema=%#v", add)
	}
}

func markProgressRowIDs(domain Domain, openLotID string) []string {
	ids, err := newExprDomain(domain, nil, "").resolveRead(ReadDef{
		Entity: EntityType("pallet"),
		Where:  "lotId = '" + openLotID + "' and $exists(weight) and $not(progress = 'done')",
		Key:    "id",
	}, "", "", nil)
	if err != nil {
		return nil
	}
	return ids
}

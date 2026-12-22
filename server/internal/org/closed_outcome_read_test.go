package org

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func endedLoad(t *testing.T) (*loadHarness, *DomainLoader, OrgConfig) {
	t.Helper()
	cfg := earlyCloseConfig(t)
	h := newLoadHarness(t, NewMemoryDomainStore(), cfg)
	h.must(h.register(map[string]any{"code": "L1"}))
	h.must(h.commit("plan", "L1", map[string]any{}))
	h.must(h.openPallet("L1", "L1-P1"))
	h.must(h.commit("sample", "L1", map[string]any{"last": false}))
	h.must(h.commit("decide", "L1", map[string]any{"decision": "rejected", "rejectionReason": "wet\ncardboard"}))
	return h, &DomainLoader{Domains: h.domains, Configs: h.committer.Configs}, cfg
}

func TestEndedInstanceOffersNothing(t *testing.T) {
	_, loader, cfg := endedLoad(t)
	loaded, err := loader.LoadForStreamInstance(t.Context(), loadScope, loadOp, "L1")
	if err != nil {
		t.Fatal(err)
	}
	if refs := CollectActionableTaskRefs(cfg, loaded.Worklist); len(refs) != 0 {
		t.Errorf("actionable = %+v", refs)
	}
	done := map[string]bool{"load/register": true, "load/plan": true, "load/sample": true, "load/decide": true, "pallet/open": true}
	for _, job := range loaded.Worklist.Jobs {
		if job.CanStart || len(job.ProvisionalStarts) > 0 {
			t.Errorf("Job %s is offered: %v %+v", job.JobID, job.CanStart, job.ProvisionalStarts)
		}
		for _, inst := range job.Instances {
			if len(inst.BlockedReasons) > 0 {
				t.Errorf("%s/%s waits for %v", job.JobID, inst.ID, inst.BlockedReasons)
			}
			for task, status := range inst.Tasks {
				want := TaskStatusUpcoming
				if done[job.JobID+"/"+task] {
					want = TaskStatusDone
				}
				if status != want {
					t.Errorf("%s/%s/%s = %s, want %s", job.JobID, inst.ID, task, status, want)
				}
			}
		}
	}
}

func TestEndedInstanceMountsNoForm(t *testing.T) {
	_, loader, _ := endedLoad(t)
	for _, address := range [][3]string{
		{"load", "ship", "L1"},
		{"load", "sample", "L1"},
		{"load", "ship", "new"},
		{"pallet", "open", "new"},
		{"pallet", "weigh", "new"},
		{"pallet", "weigh", "L1-P1"},
	} {
		_, err := loader.LoadTaskBundleForStreamInstance(t.Context(), loadScope, loadOp, address[0], address[1], address[2], "L1")
		if !errors.Is(err, ErrTaskBundleForbidden) {
			t.Errorf("%v: err = %v, want forbidden", address, err)
		}
	}
}

func TestEndedInstanceTimeline(t *testing.T) {
	h, _, cfg := endedLoad(t)
	focus, err := TimelineInstance("L1")
	if err != nil {
		t.Fatal(err)
	}
	view := BuildOrgTimelineView(cfg, h.closed("L1"), loadOp, "loads", focus)

	if view.Status != StreamInstanceEnded {
		t.Errorf("status = %q", view.Status)
	}
	want := TimelineOutcomeDTO{Label: "Respinto", Reason: "wet\ncardboard", By: "Olga B.", At: "2026-12-22T09:00:00Z", AtHuman: "22 Dec 2026 at 09:00 UTC"}
	if view.Outcome == nil || *view.Outcome != want {
		t.Errorf("outcome = %+v, want %+v", view.Outcome, want)
	}
	var substeps []TimelineSubstepDTO
	for _, step := range view.Steps {
		substeps = append(substeps, step.Substeps...)
		for _, row := range step.Rows {
			substeps = append(substeps, row.Substeps...)
		}
	}
	for _, sub := range substeps {
		done := sub.Status == string(TaskStatusDone)
		if !done && sub.Status != string(TaskStatusUpcoming) || sub.OrgActionable || sub.BlockedReason != "" || (sub.Href != "") != done {
			t.Errorf("substep = %+v", sub)
		}
	}
}

func TestFinishedInstanceTimelineHasNoOutcome(t *testing.T) {
	cfg := earlyCloseConfig(t)
	h := newLoadHarness(t, NewMemoryDomainStore(), cfg)
	h.must(h.register(map[string]any{"code": "L1"}))
	h.must(h.commit("plan", "L1", map[string]any{}))
	h.must(h.openPallet("L1", "L1-P1"))
	h.must(h.commit("sample", "L1", map[string]any{"last": true}))
	h.must(h.commit("decide", "L1", map[string]any{"decision": "accepted"}))
	h.must(h.commit("ship", "L1", map[string]any{}))
	for _, pallet := range []string{"L1-P1", "L1-P2"} {
		if pallet == "L1-P2" {
			h.must(h.openPallet("L1", pallet))
		}
		h.must(h.committer.Commit(t.Context(), loadScope, loadOp, CommitRequest{TaskPath: "pallet/weigh", JobInstanceID: pallet, StreamInstanceID: "L1", Value: map[string]any{"weight": 1}}))
	}
	focus, err := TimelineInstance("L1")
	if err != nil {
		t.Fatal(err)
	}
	view := BuildOrgTimelineView(cfg, h.closed("L1"), loadOp, "loads", focus)
	if view.Status != StreamInstanceDone || view.Outcome != nil {
		t.Errorf("status = %q, outcome = %+v", view.Status, view.Outcome)
	}
}

// A submit: many Task may never be submitted: its doneWhen can hold on what other Tasks did.
func TestFinishedInstanceKeepsATaskDoneWithoutSubmissions(t *testing.T) {
	raw, err := os.ReadFile("testdata/early-close.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseOrgConfigYAML([]byte(strings.Replace(string(raw),
		"doneWhen: $lookup($domain.load, $instance.id).sampled = true",
		`doneWhen: $lookup($domain.load, $instance.id).decision = "accepted"`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	h := newLoadHarness(t, NewMemoryDomainStore(), cfg)
	h.must(h.register(map[string]any{"code": "L1"}))
	h.must(h.commit("plan", "L1", map[string]any{}))
	h.must(h.commit("decide", "L1", map[string]any{"decision": "accepted"}))
	h.must(h.commit("ship", "L1", map[string]any{}))
	for _, pallet := range []string{"L1-P1", "L1-P2"} {
		h.must(h.openPallet("L1", pallet))
		h.must(h.committer.Commit(t.Context(), loadScope, loadOp, CommitRequest{TaskPath: "pallet/weigh", JobInstanceID: pallet, StreamInstanceID: "L1", Value: map[string]any{"weight": 1}}))
	}

	loader := &DomainLoader{Domains: h.domains, Configs: h.committer.Configs}
	loaded, err := loader.LoadForStreamInstance(t.Context(), loadScope, loadOp, "L1")
	if err != nil {
		t.Fatal(err)
	}
	job, _ := worklistJobByID(loaded.Worklist, "load")
	inst, _ := worklistInstance(job, "L1")
	if inst.Tasks["sample"] != TaskStatusDone {
		t.Errorf("worklist sample = %s", inst.Tasks["sample"])
	}
	focus, err := TimelineInstance("L1")
	if err != nil {
		t.Fatal(err)
	}
	view := BuildOrgTimelineView(cfg, h.closed("L1"), loadOp, "loads", focus)
	if view.Status != StreamInstanceDone {
		t.Errorf("status = %q", view.Status)
	}
	for _, step := range view.Steps {
		for _, sub := range step.Substeps {
			if sub.Status != string(TaskStatusDone) {
				t.Errorf("substep %s = %s", sub.SubstepID, sub.Status)
			}
		}
	}
}

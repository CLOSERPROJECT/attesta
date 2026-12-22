package org

import (
	"testing"
	"time"
)

func TestOrderedTaskIDsPreservesAuthoredOrder(t *testing.T) {
	tasks := []TaskConfig{
		{"id": "truckArrive"},
		{"id": "register"},
		{"id": "weightCheck"},
	}
	got := OrderedTaskIDs(tasks)
	want := []string{"truckArrive", "register", "weightCheck"}
	if len(got) != len(want) {
		t.Fatalf("len=%d want %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order[%d]=%q want %q", i, got[i], want[i])
		}
	}
}

func gatesOf(cfg OrgConfig, domain Domain, jobID, taskID, jobInstanceID string) TaskEligibility {
	return EvaluateTaskEligibility(cfg, newExprDomain(domain, cfg.Catalogs, ""), TaskInstance{
		Ref: TaskPathRef{JobID: jobID, TaskID: taskID}, JobInstanceID: jobInstanceID,
	})
}

// sequenceOk is the attribute Commit sends to Cerbos.
func sequenceOk(cfg OrgConfig, domain Domain, jobID, taskID, jobInstanceID string) bool {
	gates := gatesOf(cfg, domain, jobID, taskID, jobInstanceID)
	return !gates.Done && gates.StartsWhenOk
}

func intakePathCfg() OrgConfig {
	return OrgConfig{
		Jobs: OrderedObject{
			Keys: []string{"intake"},
			Values: map[string]any{
				"intake": Job{Repeatable: true, Tasks: []TaskConfig{
					{"id": "truckArrive"},
					{"id": "register", "submit": "many", "doneWhen": "false"},
					{"id": "weightCheck"},
				}},
			},
		},
	}
}

func TestTaskEligibilityDoneLaw(t *testing.T) {
	cfg := intakePathCfg()
	empty := EmptyDomain()

	first := gatesOf(cfg, empty, "intake", "truckArrive", "")
	if first.Done {
		t.Fatalf("first leaf = %#v, want not done", first)
	}

	registerOpen := gatesOf(cfg, empty, "intake", "register", "T1")
	if registerOpen.Done {
		t.Fatalf("register many before submit = %#v, want not done", registerOpen)
	}

	afterArrive := Domain{Submissions: []Submission{sub("intake", "truckArrive", "T1")}}
	arriveDone := gatesOf(cfg, afterArrive, "intake", "truckArrive", "T1")
	if !arriveDone.Done {
		t.Fatalf("truckArrive submitted = %#v, want done", arriveDone)
	}

	registerStillOpen := gatesOf(cfg, afterArrive, "intake", "register", "T1")
	if registerStillOpen.Done {
		t.Fatalf("register many after arrive = %#v, want not done", registerStillOpen)
	}
}

func TestTaskEligibilityManyDoneWhenBoolean(t *testing.T) {
	cfg := OrgConfig{
		Jobs: OrderedObject{
			Keys: []string{"session"},
			Values: map[string]any{
				"session": Job{Tasks: []TaskConfig{
					{"id": "repeat", "submit": "many", "doneWhen": `$lookup($domain.truck, $instance.id).fullyUnloaded = true`},
				}},
			},
		},
	}
	ref := TaskPathRef{JobID: "session", TaskID: "repeat"}

	open := EmptyDomain()
	if gatesOf(cfg, open, ref.JobID, ref.TaskID, "T1").Done {
		t.Fatal("many doneWhen false → not done")
	}

	sealed := EmptyDomain()
	putKind(&sealed, "truck", EntityMap{"T1": {"fullyUnloaded": true}})
	if !gatesOf(cfg, sealed, ref.JobID, ref.TaskID, "T1").Done {
		t.Fatal("many doneWhen true → done (N=0 Submissions still done)")
	}
}

func TestTaskEligibilityManyDoneWhenSetComplete(t *testing.T) {
	cfg := OrgConfig{
		Jobs: OrderedObject{
			Keys: []string{"session"},
			Values: map[string]any{
				"session": Job{Tasks: []TaskConfig{
					{"id": "weigh", "submit": "many", "doneWhen": map[string]any{
						"entity": "pallet",
						"where":  "lotId = $instance.id",
						"each":   "$exists(weight)",
					}},
				}},
			},
		},
	}
	ref := TaskPathRef{JobID: "session", TaskID: "weigh"}

	partial := EmptyDomain()
	putKind(&partial, "pallet", EntityMap{
		"P1": {"lotId": "L1", "weight": 10},
		"P2": {"lotId": "L1"},
	})
	if gatesOf(cfg, partial, ref.JobID, ref.TaskID, "L1").Done {
		t.Fatal("incomplete set → not done")
	}

	complete := EmptyDomain()
	putKind(&complete, "pallet", EntityMap{
		"P1": {"lotId": "L1", "weight": 10},
		"P2": {"lotId": "L1", "weight": 20},
	})
	if !gatesOf(cfg, complete, ref.JobID, ref.TaskID, "L1").Done {
		t.Fatal("set complete → done")
	}

	grown := complete
	putKind(&grown, "pallet", EntityMap{
		"P1": {"lotId": "L1", "weight": 10},
		"P2": {"lotId": "L1", "weight": 20},
		"P3": {"lotId": "L1"},
	})
	if gatesOf(cfg, grown, ref.JobID, ref.TaskID, "L1").Done {
		t.Fatal("set grew with incomplete entity → not done again")
	}
}

func TestSequenceOkIsNotDoneAndStartsWhen(t *testing.T) {
	cfg := intakePathCfg()
	domain := Domain{Submissions: []Submission{sub("intake", "truckArrive", "T1")}}
	// No Unlock half: weightCheck is sequenceOk before register Submission.
	if !sequenceOk(cfg, domain, "intake", "weightCheck", "T1") {
		t.Fatal("sequenceOk before register (readyWhen is separate)")
	}
	domain.Submissions = append(domain.Submissions, sub("intake", "weightCheck", "T1"))
	if sequenceOk(cfg, domain, "intake", "weightCheck", "T1") {
		t.Fatal("sequenceOk after once Submission must be false (done)")
	}
}

func TestTaskEligibilityHasNoSiblingGate(t *testing.T) {
	cfg := intakePathCfg()
	domain := Domain{Submissions: []Submission{sub("intake", "truckArrive", "T1")}}
	for taskID, want := range map[string]TaskEligibility{
		"truckArrive": {Done: true, StartsWhenOk: true},
		"register":    {StartsWhenOk: true, ReadyWhenOk: true},
		"weightCheck": {StartsWhenOk: true, ReadyWhenOk: true},
	} {
		if got := gatesOf(cfg, domain, "intake", taskID, "T1"); got != want {
			t.Errorf("%s = %+v, want %+v", taskID, got, want)
		}
	}
}

func TestSequenceOkDeniesManyWhenDoneWhenTrue(t *testing.T) {
	cfg := OrgConfig{
		Jobs: OrderedObject{
			Keys: []string{"session"},
			Values: map[string]any{
				"session": Job{Tasks: []TaskConfig{
					{"id": "repeat", "submit": "many", "doneWhen": "true"},
				}},
			},
		},
	}
	ref := TaskPathRef{JobID: "session", TaskID: "repeat"}
	if sequenceOk(cfg, EmptyDomain(), ref.JobID, ref.TaskID, "S1") {
		t.Fatal("many doneWhen true ⇒ SequenceOk false (same class as once-done)")
	}
}

func TestWorklistManyDoneBeforeReadyWhen(t *testing.T) {
	cfg := OrgConfig{
		ID:     "dw-order",
		Org:    "cardorg",
		Stream: streamForAnchor("card", "Cardinality", "session"),
		Jobs: OrderedObject{
			Keys: []string{"session"},
			Values: map[string]any{
				"session": Job{
					Repeatable: true,
					Tasks: []TaskConfig{
						{
							"id": "repeat", "submit": "many", "roles": []any{"operator"},
							"doneWhen":  "true",
							"readyWhen": "true",
						},
					},
				},
			},
		},
	}
	op := OperatorIdentity{UserID: "ada", Org: "cardorg", Roles: []string{"operator"}}
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{{JobID: "session", ID: "S1", Label: "S1"}}
	wl := projectWorklistUnfiltered(cfg, domain, op)
	inst := wl.Jobs[0].Instances[0]
	if inst.Tasks["repeat"] != TaskStatusDone {
		t.Fatalf("doneWhen true wins over readyWhen true → status = %q, want done", inst.Tasks["repeat"])
	}
}

func sub(jobID, taskID, instanceID string) Submission {
	return Submission{
		JobID:         jobID,
		TaskID:        taskID,
		JobInstanceID: instanceID,
		Timestamp:     "2026-10-29T15:00:00Z",
		UserID:        "ada",
		Facts:         map[string]any{},
	}
}

// $today is the day of the Commit's own clock for doneWhen as for readyWhen.
func TestCommitReadsEveryGateOnItsOwnClock(t *testing.T) {
	cfg := rulesConfig(t)
	task, _ := TaskByID(cfg.Jobs.Values["visit"].(Job).Tasks, "many")
	delete(task, "readyWhen")
	task["doneWhen"] = `$today >= "2030-01-01"`
	for day, want := range map[int]RefusalCode{2026: "", 2030: CodeTaskDone} {
		h := newRulesHarness(t, cfg, roleAuthorizer{}, OperatorIdentity{UserID: "olga", Org: "acme", Roles: operatorOnly}, rulesDomain())
		h.api.TaskCommitter.Now = func() time.Time { return time.Date(day, 6, 1, 9, 0, 0, 0, time.UTC) }
		_, err := h.api.TaskCommitter.Commit(t.Context(), rulesScope, h.op, CommitRequest{
			TaskPath: "visit/many", JobInstanceID: "V1", StreamInstanceID: "V1", Value: map[string]any{},
		})
		got := RefusalCode("")
		var ce *Refusal
		if asRefusal(err, &ce) {
			got = ce.Code
		}
		if got != want {
			t.Errorf("%d: commit = %v, want %q", day, err, want)
		}
	}
}

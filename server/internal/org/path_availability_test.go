package org

import "testing"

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

func TestEvaluatePathAvailabilityDoneLaw(t *testing.T) {
	cfg := intakePathCfg()
	empty := EmptyDomain()

	first := EvaluatePathAvailability(cfg, empty, TaskPathRef{JobID: "intake", TaskID: "truckArrive"}, "")
	if first.Done {
		t.Fatalf("first leaf = %#v, want not done", first)
	}

	registerOpen := EvaluatePathAvailability(cfg, empty, TaskPathRef{JobID: "intake", TaskID: "register"}, "T1")
	if registerOpen.Done {
		t.Fatalf("register many before submit = %#v, want not done", registerOpen)
	}

	afterArrive := Domain{Submissions: []Submission{sub("intake", "truckArrive", "T1")}}
	arriveDone := EvaluatePathAvailability(cfg, afterArrive, TaskPathRef{JobID: "intake", TaskID: "truckArrive"}, "T1")
	if !arriveDone.Done {
		t.Fatalf("truckArrive submitted = %#v, want done", arriveDone)
	}

	registerStillOpen := EvaluatePathAvailability(cfg, afterArrive, TaskPathRef{JobID: "intake", TaskID: "register"}, "T1")
	if registerStillOpen.Done {
		t.Fatalf("register many after arrive = %#v, want not done", registerStillOpen)
	}
}

func TestEvaluatePathAvailabilityManyDoneWhenBoolean(t *testing.T) {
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
	if EvaluatePathAvailability(cfg, open, ref, "T1").Done {
		t.Fatal("many doneWhen false → not done")
	}

	sealed := EmptyDomain()
	putKind(&sealed, "truck", EntityMap{"T1": {"fullyUnloaded": true}})
	if !EvaluatePathAvailability(cfg, sealed, ref, "T1").Done {
		t.Fatal("many doneWhen true → done (N=0 Submissions still done)")
	}
}

func TestEvaluatePathAvailabilityManyDoneWhenSetComplete(t *testing.T) {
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
	if EvaluatePathAvailability(cfg, partial, ref, "L1").Done {
		t.Fatal("incomplete set → not done")
	}

	complete := EmptyDomain()
	putKind(&complete, "pallet", EntityMap{
		"P1": {"lotId": "L1", "weight": 10},
		"P2": {"lotId": "L1", "weight": 20},
	})
	if !EvaluatePathAvailability(cfg, complete, ref, "L1").Done {
		t.Fatal("set complete → done")
	}

	grown := complete
	putKind(&grown, "pallet", EntityMap{
		"P1": {"lotId": "L1", "weight": 10},
		"P2": {"lotId": "L1", "weight": 20},
		"P3": {"lotId": "L1"},
	})
	if EvaluatePathAvailability(cfg, grown, ref, "L1").Done {
		t.Fatal("set grew with incomplete entity → not done again")
	}
}

func TestSequenceOkForPathIsNotDoneAndStartsWhen(t *testing.T) {
	cfg := intakePathCfg()
	domain := Domain{Submissions: []Submission{sub("intake", "truckArrive", "T1")}}
	// No Unlock half: weightCheck is sequenceOk before register Submission.
	if !sequenceOkForPath(cfg, domain, TaskPathRef{JobID: "intake", TaskID: "weightCheck"}, "T1") {
		t.Fatal("sequenceOk before register (readyWhen is separate)")
	}
	domain.Submissions = append(domain.Submissions, sub("intake", "weightCheck", "T1"))
	if sequenceOkForPath(cfg, domain, TaskPathRef{JobID: "intake", TaskID: "weightCheck"}, "T1") {
		t.Fatal("sequenceOk after once Submission must be false (done)")
	}
}

func TestProjectTaskReadinessMapsPathAvailability(t *testing.T) {
	cfg := intakePathCfg()
	domain := Domain{Submissions: []Submission{sub("intake", "truckArrive", "T1")}}

	if got := projectTaskReadiness(cfg, newExprDomain(domain, cfg.Catalogs, ""), "intake", "truckArrive", "T1"); got != taskFinished {
		t.Fatalf("truckArrive readiness = %v", got)
	}
	if got := projectTaskReadiness(cfg, newExprDomain(domain, cfg.Catalogs, ""), "intake", "register", "T1"); got != taskReady {
		t.Fatalf("register readiness = %v, want ready (no sibling gate)", got)
	}
	if got := projectTaskReadiness(cfg, newExprDomain(domain, cfg.Catalogs, ""), "intake", "weightCheck", "T1"); got != taskReady {
		t.Fatalf("weightCheck readiness = %v, want ready (no Unlock gate)", got)
	}
}

func TestSequenceOkForPathDeniesManyWhenDoneWhenTrue(t *testing.T) {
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
	if sequenceOkForPath(cfg, EmptyDomain(), ref, "S1") {
		t.Fatal("many doneWhen true ⇒ SequenceOk false (same class as once-done)")
	}
}

func TestWorklistManyDoneBeforeReadyWhen(t *testing.T) {
	cfg := OrgConfig{
		ID:  "dw-order",
		Org: "cardorg",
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

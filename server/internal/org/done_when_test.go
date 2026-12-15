package org

import (
	"strings"
	"testing"
)

func TestValidateDoneWhenManyRequires(t *testing.T) {
	err := validateTaskConfigs([]TaskConfig{
		{"id": "a", "submit": "many"},
	})
	if err == nil || !strings.Contains(err.Error(), "doneWhen") {
		t.Fatalf("many without doneWhen err = %v", err)
	}

	if err := validateTaskConfigs([]TaskConfig{
		{"id": "a", "submit": "many", "doneWhen": "true"},
	}); err != nil {
		t.Fatalf("many with boolean doneWhen = %v", err)
	}
}

func TestValidateDoneWhenForbiddenOnOnce(t *testing.T) {
	err := validateTaskConfigs([]TaskConfig{
		{"id": "a", "doneWhen": "true"},
	})
	if err == nil || !strings.Contains(err.Error(), "doneWhen") {
		t.Fatalf("once (default) with doneWhen err = %v", err)
	}

	err = validateTaskConfigs([]TaskConfig{
		{"id": "a", "submit": "once", "doneWhen": "true"},
	})
	if err == nil || !strings.Contains(err.Error(), "doneWhen") {
		t.Fatalf("submit once with doneWhen err = %v", err)
	}
}

func TestValidateDoneWhenSetForm(t *testing.T) {
	err := validateTaskConfigs([]TaskConfig{
		{
			"id":     "a",
			"submit": "many",
			"doneWhen": map[string]any{
				"entity": "pallet",
				"where":  "lotId = $instance.id",
				"each":   "$exists(weight)",
			},
		},
	})
	if err != nil {
		t.Fatalf("valid set form = %v", err)
	}

	err = validateTaskConfigs([]TaskConfig{
		{
			"id":     "a",
			"submit": "many",
			"doneWhen": map[string]any{
				"where": "true",
				"each":  "true",
			},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "entity") {
		t.Fatalf("set form missing entity err = %v", err)
	}

	err = validateTaskConfigs([]TaskConfig{
		{"id": "a", "submit": "many", "doneWhen": 1},
	})
	if err == nil || !strings.Contains(err.Error(), "doneWhen") {
		t.Fatalf("invalid doneWhen type err = %v", err)
	}
}

func TestValidateDoneWhenEntityKind(t *testing.T) {
	cfg := OrgConfig{
		ID:       "dw",
		Timezone: "UTC",
		Org:      "dworg",
		Stream:   streamForAnchor("dw", "DoneWhen", "session"),
		Domain: map[string]any{
			"entities": map[string]any{
				"pallet": map[string]any{"fields": []any{}},
			},
		},
		Jobs: OrderedObject{
			Keys: []string{"session"},
			Values: map[string]any{
				"session": Job{
					Repeatable: true,
					InstanceID: "'S1'",
					Label:      "'S1'",
					Tasks: []TaskConfig{
						{
							"id":     "repeat",
							"submit": "many",
							"doneWhen": map[string]any{
								"entity": "unknown",
								"where":  "true",
								"each":   "true",
							},
						},
					},
				},
			},
		},
	}
	err := ValidateOrgConfig(cfg)
	if err == nil || !strings.Contains(err.Error(), "entity") {
		t.Fatalf("unknown entity kind err = %v", err)
	}

	job := cfg.Jobs.Values["session"].(Job)
	job.Tasks[0]["doneWhen"] = map[string]any{
		"entity": "pallet",
		"where":  "true",
		"each":   "true",
	}
	cfg.Jobs.Values["session"] = job
	if err := ValidateOrgConfig(cfg); err != nil {
		t.Fatalf("known entity kind = %v", err)
	}
}

func TestEvaluateDoneWhenBoolean(t *testing.T) {
	ok, err := evaluateDoneWhen(newExprDomain(EmptyDomain(), nil, ""), "false", "")
	if err != nil || ok {
		t.Fatalf("false → not done, got ok=%v err=%v", ok, err)
	}
	ok, err = evaluateDoneWhen(newExprDomain(EmptyDomain(), nil, ""), "true", "")
	if err != nil || !ok {
		t.Fatalf("true → done, got ok=%v err=%v", ok, err)
	}

	empty := EmptyDomain()
	ok, err = evaluateDoneWhen(newExprDomain(empty, nil, ""), `$lookup($domain.truck, $instance.id).fullyUnloaded = true`, "T1")
	if err != nil || ok {
		t.Fatalf("missing flag → not done, got ok=%v err=%v", ok, err)
	}
	withFlag := empty
	putKind(&withFlag, "truck", EntityMap{"T1": {"fullyUnloaded": true}})
	ok, err = evaluateDoneWhen(newExprDomain(withFlag, nil, ""), `$lookup($domain.truck, $instance.id).fullyUnloaded = true`, "T1")
	if err != nil || !ok {
		t.Fatalf("flag set → done, got ok=%v err=%v", ok, err)
	}
}

func TestEvaluateDoneWhenSetForm(t *testing.T) {
	set := map[string]any{
		"entity": "pallet",
		"where":  "lotId = $instance.id",
		"each":   "$exists(weight)",
	}

	empty := EmptyDomain()
	ok, err := evaluateDoneWhen(newExprDomain(empty, nil, ""), set, "L1")
	if err != nil || ok {
		t.Fatalf("empty match → not done, got ok=%v err=%v", ok, err)
	}

	partial := EmptyDomain()
	putKind(&partial, "pallet", EntityMap{
		"P1": {"lotId": "L1", "weight": 10},
		"P2": {"lotId": "L1"},
	})
	ok, err = evaluateDoneWhen(newExprDomain(partial, nil, ""), set, "L1")
	if err != nil || ok {
		t.Fatalf("partial set → not done, got ok=%v err=%v", ok, err)
	}

	complete := EmptyDomain()
	putKind(&complete, "pallet", EntityMap{
		"P1": {"lotId": "L1", "weight": 10},
		"P2": {"lotId": "L1", "weight": 20},
	})
	ok, err = evaluateDoneWhen(newExprDomain(complete, nil, ""), set, "L1")
	if err != nil || !ok {
		t.Fatalf("all each → done, got ok=%v err=%v", ok, err)
	}

	otherLot := EmptyDomain()
	putKind(&otherLot, "pallet", EntityMap{
		"P9": {"lotId": "L2", "weight": 1},
	})
	ok, err = evaluateDoneWhen(newExprDomain(otherLot, nil, ""), set, "L1")
	if err != nil || ok {
		t.Fatalf("where matches none → not done, got ok=%v err=%v", ok, err)
	}
}

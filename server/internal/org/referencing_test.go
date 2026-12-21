package org

import (
	"fmt"
	"strings"
	"testing"
)

func referencingDomain() Domain {
	d := EmptyDomain()
	putKind(&d, "lot", EntityMap{
		"L1": {"truckId": "T1", "status": "open"},
		"L2": {"truckId": "T1", "status": "closed"},
		"L3": {"truckId": "T2", "status": "closed"},
		"L4": {"status": "open"},
	})
	return d
}

func TestReferencingInTaskGates(t *testing.T) {
	ev := newExprDomain(referencingDomain(), nil, "")
	for expr, want := range map[string]bool{
		`$count($referencing("lot", "truckId", $instance.id)) = 2`:                                    true,
		`$count($referencing('lot', 'truckId', $instance.id)[status = "open"]) = 1`:                   true,
		`$referencing("lot", "truckId", "T2").status = "closed"`:                                      true,
		`$count($referencing("lot", "truckId", "T9")) = 0`:                                            true,
		`$count($referencing("lot", "truckId", $lookup($domain.lot, "L4").truckId)) = 0`:              true,
		`$count($referencing("pallet", "lotId", "L1")) = 0`:                                           true,
		`($ls := $referencing("lot", "truckId", "T2"); $count($ls[status = "closed"]) = $count($ls))`: true,
		`$count($referencing("lot", "truckId", $instance.id)) = 3`:                                    false,
	} {
		got, err := evaluateReadyWhen(ev, expr, "T1")
		if err != nil || got != want {
			t.Errorf("readyWhen %s = %v, %v; want %v", expr, got, err, want)
		}
		if got, err := evaluateDoneWhen(ev, expr, "T1"); err != nil || got != want {
			t.Errorf("doneWhen %s = %v, %v; want %v", expr, got, err, want)
		}
	}
	reason := evaluateBlockedReason(ev, map[string]any{
		"blockedReason": `$string($count($referencing("lot", "truckId", $instance.id))) & " lots"`,
	}, "T1", nil)
	if reason != "2 lots" {
		t.Errorf("blockedReason = %q", reason)
	}
}

func TestReferencingRejectsABadCall(t *testing.T) {
	ev := newExprDomain(referencingDomain(), nil, "")
	for _, expr := range []string{
		`$count($referencing("lot", "truckId")) = 0`,
		`$count($referencing("lot", "truckId", 7)) = 0`,
		`$count($referencing("lot", 7, "T1")) = 0`,
	} {
		if ok, err := evaluateReadyWhen(ev, expr, "T1"); err == nil || ok {
			t.Errorf("%s = %v, %v; want an error", expr, ok, err)
		}
	}
}

func TestExprReferencingInParallel(t *testing.T) {
	ev := newExprDomain(referencingDomain(), nil, "")
	inParallel(t, 8, 200, func(worker int) error {
		truck, want := "T1", 2
		if worker%2 == 1 {
			truck, want = "T2", 1
		}
		expr := fmt.Sprintf(`$count($referencing("lot", "truckId", $instance.id)) = %d`, want)
		if ok, err := evaluateReadyWhen(ev, expr, truck); err != nil || !ok {
			return fmt.Errorf("%s: %v, %v", truck, ok, err)
		}
		return nil
	})
}

func TestValidateReferencing(t *testing.T) {
	const good = `$count($referencing("lot", "truckId", $instance.id)) > 0`
	build := func(task TaskConfig) OrgConfig {
		task["id"] = "weigh"
		cfg := OrgConfig{}
		cfg.Domain.Entities = map[string]EntityKindSpec{
			"truck":  {},
			"lot":    {Fields: []string{"status"}, Refs: map[string]string{"truckId": "truck"}},
			"pv-lot": {Refs: map[string]string{"truckId": "truck"}},
		}
		cfg.Jobs = OrderedObject{Keys: []string{"job"}, Values: map[string]any{
			"job": Job{Tasks: []TaskConfig{task}},
		}}
		return cfg
	}
	for name, task := range map[string]TaskConfig{
		"readyWhen":              {"readyWhen": good},
		"doneWhen":               {"doneWhen": good},
		"blockedReason":          {"blockedReason": good},
		"line breaks":            {"readyWhen": "$count( $referencing (\n 'lot',\n 'truckId',\n $instance.id )) > 0"},
		"quoted text":            {"readyWhen": `"$referencing" = "x"`},
		"comment":                {"readyWhen": `/* $referencing reads by ref; don't filter */ ` + good},
		"comment inside a call":  {"readyWhen": `$referencing(/* kind */ "lot", "truckId", $instance.id)`},
		"comment marker in text": {"readyWhen": `"/*" = "x" or ` + good + ` or "*/" = "x"`},
		"hyphenated kind":        {"readyWhen": `$referencing("pv-lot", "truckId", $instance.id)`},
	} {
		if err := validateReferencing(build(task)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, tc := range map[string]struct {
		task TaskConfig
		want string
	}{
		"unknown kind":     {TaskConfig{"readyWhen": `$referencing("van", "truckId", "x")`}, `"van"`},
		"field, not a ref": {TaskConfig{"readyWhen": `$referencing("lot", "status", "x")`}, `"status"`},
		"computed kind":    {TaskConfig{"readyWhen": `$referencing($k, "truckId", "x")`}, "quoted"},
		"computed field":   {TaskConfig{"readyWhen": `$referencing("lot", $f, "x")`}, "quoted"},
		"alias":            {TaskConfig{"readyWhen": `($r := $referencing; true)`}, "quoted"},
		"one good one bad": {TaskConfig{"readyWhen": good + ` and $referencing($k, "truckId", "x")`}, "quoted"},
		"quoted lookalike": {TaskConfig{"readyWhen": `"$referencing('lot', 'truckId', x)" != "" and $referencing($k, "truckId", "x")`}, "quoted"},
		"backtick name":    {TaskConfig{"readyWhen": "$referencing(`lot`, `truckId`, \"x\")"}, "quoted"},
		"set form":         {TaskConfig{"doneWhen": map[string]any{"entity": "lot", "where": good, "each": "true"}}, "only"},
		"chrome":           {TaskConfig{"chrome": map[string]any{"n": map[string]any{"kind": "readonly", "expr": good}}}, "only"},
		"transform":        {TaskConfig{"onSubmit": map[string]any{"transform": []any{map[string]any{"op": "bind", "expr": good}}}}, "only"},
	} {
		err := validateReferencing(build(tc.task))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, tc.want)
		}
	}
}

func TestValidateOrgConfigRunsReferencing(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	job, ok := AsJob(cfg.Jobs.Values["lot_processing"])
	if !ok {
		t.Fatal("no lot_processing Job")
	}
	job.Tasks[0]["readyWhen"] = `$count($referencing("pallet", "weight", $instance.id)) > 0`
	cfg.Jobs.Values["lot_processing"] = job
	if err := ValidateOrgConfig(cfg); err == nil || !strings.Contains(err.Error(), "is not a ref of") {
		t.Fatalf("err = %v", err)
	}
}

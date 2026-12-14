package org

import (
	"reflect"
	"testing"
)

func exprDomainFixture() Domain {
	d := EmptyDomain()
	putKind(&d, "lot", EntityMap{
		"L1": {"client": "CO", "truckId": "T1", "tags": []any{"a", "b"}},
		"L2": {"client": "DA", "truckId": "T1", "tags": []any{"c"}},
	})
	d.JobInstances = []JobInstance{{JobID: "lot_processing", ID: "L1", Label: "Lotto L1"}}
	d.Submissions = []Submission{
		{JobID: "intake", TaskID: "register", JobInstanceID: "T1", Timestamp: "2026-01-02", Facts: map[string]any{"n": 1.0}},
		{JobID: "intake", TaskID: "truckArrive", JobInstanceID: "T1", Timestamp: "2026-01-01", Facts: map[string]any{"n": 2.0}},
	}
	return d
}

func TestExprDomainBagNotMutated(t *testing.T) {
	d := exprDomainFixture()
	ev := newExprDomain(d, nil)
	// Entity facts are shared with d, so compare against a detached copy.
	want := deepCloneJSON(domainBag(d))
	exprs := []string{
		`$domain ~> |submissions|{"x":1}|`,
		`$domain ~> |lot.*|{"x":1}, ["tags"]|`,
		`$domain.submissions ~> |$|{"x":1}|`,
		`$sort($domain.submissions, function($a, $b){ $a.timestamp > $b.timestamp })`,
		`$domain.submissions^(timestamp)`,
		`$append($domain.submissions, [{"x": 1}])`,
		`$merge([$domain.lot, {"L3": {}}])`,
		`$spread($domain.lot)`,
		`$sift($domain.lot, function($v){ $v.client = "CO" })`,
		`$domain.submissions[taskId = "register"].facts`,
		`$domain.lot.*[truckId = "T1"]`,
	}
	for _, expr := range exprs {
		if _, err := evaluateExpr(expr, nil, ev.bindings("L1", nil)); err != nil {
			t.Fatalf("%s: %v", expr, err)
		}
		if !reflect.DeepEqual(deepCloneJSON(ev.bag), want) {
			t.Fatalf("%s mutated the shared $domain bag", expr)
		}
	}
}

func TestExprDomainBindingsAreFreshPerCall(t *testing.T) {
	ev := newExprDomain(exprDomainFixture(), nil)
	ids, err := ev.resolveRead(ReadDef{Entity: "lot", Where: `$instance.label = "Lotto L1"`, Key: "id"}, "L1", "Lotto L1", nil)
	if err != nil || !reflect.DeepEqual(ids, []string{"L1", "L2"}) {
		t.Fatalf("resolveRead = %v, %v", ids, err)
	}
	if next := ev.bindings("", nil); next["instance"] != nil {
		t.Fatalf("resolveRead leaked $instance into the next bindings: %#v", next["instance"])
	}
	a, b := ev.bindings("L1", nil), ev.bindings("L1", nil)
	a["today"] = "2026-01-01"
	a["instance"].(map[string]any)["label"] = "x"
	if _, leaked := b["today"]; leaked || b["instance"].(map[string]any)["label"] != nil {
		t.Fatalf("bindings share top-level state: %#v", b)
	}
}

func TestBuildFormBindingsShape(t *testing.T) {
	d := exprDomainFixture()
	catalogs := map[string]any{"tareKinds": []any{map[string]any{"key": "euro", "weight": 25}}}
	b := buildFormBindings(d, ActionableTaskRef{JobID: "lot_processing", TaskID: "weigh", JobInstanceID: "L1"}, catalogs,
		&streamBinding{Key: "pv-recovery", ID: "T1"})

	inst, _ := b["instance"].(map[string]any)
	if inst["id"] != "L1" || inst["label"] != "Lotto L1" {
		t.Fatalf("instance = %#v", inst)
	}
	stream, _ := b["stream"].(map[string]any)
	if stream["key"] != "pv-recovery" || stream["id"] != "T1" {
		t.Fatalf("stream = %#v", stream)
	}
	// JSON round trip turns Go ints into float64, which is what Chrome expressions see.
	tare := b["catalogs"].(map[string]any)["tareKinds"].([]any)[0].(map[string]any)
	if tare["weight"] != 25.0 {
		t.Fatalf("catalogs not JSON-normalized: %#v", tare["weight"])
	}
	if _, ok := b["domain"].(map[string]any)["submissions"].([]any); !ok {
		t.Fatalf("domain.submissions = %T", b["domain"].(map[string]any)["submissions"])
	}

	bare := buildFormBindings(d, ActionableTaskRef{JobID: "intake", TaskID: "register"}, nil)
	if _, has := bare["instance"]; has {
		t.Fatalf("instance bound without a Job instance: %#v", bare["instance"])
	}
	if _, has := bare["stream"]; has {
		t.Fatalf("stream bound without a binding: %#v", bare["stream"])
	}
}

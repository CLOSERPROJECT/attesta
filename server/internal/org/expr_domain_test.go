package org

import (
	"encoding/json"
	"reflect"
	"strings"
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
	ev := newExprDomain(d, nil, "")
	// Entity facts are shared with d, so compare against a detached copy.
	want := deepCloneJSON(domainBag(d))
	exprs := []string{
		`$domain ~> |lot|{"x":1}|`,
		`$domain ~> |lot.*|{"x":1}, ["tags"]|`,
		`$domain.lot ~> |$|{"x":1}|`,
		`$sort($domain.lot.*, function($a, $b){ $a.client > $b.client })`,
		`$domain.lot.*^(client)`,
		`$append($domain.lot.*, [{"x": 1}])`,
		`$merge([$domain.lot, {"L3": {}}])`,
		`$spread($domain.lot)`,
		`$sift($domain.lot, function($v){ $v.client = "CO" })`,
		`$domain.lot.*[client = "CO"].tags`,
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
	ev := newExprDomain(exprDomainFixture(), nil, "")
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
	b := buildFormBindings(newExprDomain(d, catalogs, ""), ActionableTaskRef{JobID: "lot_processing", TaskID: "weigh", JobInstanceID: "L1"},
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
	if _, has := b["domain"].(map[string]any)["submissions"]; has {
		t.Fatalf("domain bag binds submissions: %#v", b["domain"])
	}

	bare := buildFormBindings(newExprDomain(d, nil, ""), ActionableTaskRef{JobID: "intake", TaskID: "register"}, nil)
	if _, has := bare["instance"]; has {
		t.Fatalf("instance bound without a Job instance: %#v", bare["instance"])
	}
	if _, has := bare["stream"]; has {
		t.Fatalf("stream bound without a binding: %#v", bare["stream"])
	}
}

func TestDomainBagOmitsSubmissions(t *testing.T) {
	d := exprDomainFixture()
	if len(d.Submissions) == 0 {
		t.Fatal("fixture must carry Submissions")
	}
	if _, has := domainBag(d)["submissions"]; has {
		t.Fatal("domainBag binds submissions")
	}
}

func TestValidateNoSubmissionsBinding(t *testing.T) {
	const submissions = `$count($domain.submissions[taskId = "x"]) > 0`
	build := func(mutate func(map[string]any)) OrgConfig {
		raw := map[string]any{
			"jobs": map[string]any{"j": map[string]any{
				"tasks": []any{map[string]any{"id": "t"}},
			}},
		}
		mutate(raw)
		b, err := json.Marshal(raw)
		if err != nil {
			t.Fatal(err)
		}
		var cfg OrgConfig
		if err := json.Unmarshal(b, &cfg); err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	task := func(raw map[string]any) map[string]any {
		return raw["jobs"].(map[string]any)["j"].(map[string]any)["tasks"].([]any)[0].(map[string]any)
	}
	rejected := map[string]func(map[string]any){
		"readyWhen": func(r map[string]any) { task(r)["readyWhen"] = submissions },
		"chrome":    func(r map[string]any) { task(r)["chrome"] = map[string]any{"x": map[string]any{"expr": submissions}} },
		"transform": func(r map[string]any) {
			task(r)["onSubmit"] = map[string]any{"transform": []any{map[string]any{"set": map[string]any{"a": submissions}}}}
		},
		"each.where": func(r map[string]any) {
			r["stream"] = map[string]any{"steps": []any{map[string]any{"each": map[string]any{"where": submissions}}}}
		},
		"dpp":     func(r map[string]any) { r["dpp"] = map[string]any{"snapshot": map[string]any{"expr": submissions}} },
		"bracket": func(r map[string]any) { task(r)["readyWhen"] = `$count($domain["submissions"])` },
		"spaced":  func(r map[string]any) { task(r)["readyWhen"] = `$count($domain . submissions)` },
	}
	for name, mutate := range rejected {
		err := validateNoSubmissionsBinding(build(mutate))
		if err == nil || !strings.Contains(err.Error(), "$domain.submissions is not bound (ADR-0020)") {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
	ok := build(func(r map[string]any) { task(r)["readyWhen"] = `$count($domain.lot.*) > 0 and $domain.lot_submissions` })
	if err := validateNoSubmissionsBinding(ok); err != nil {
		t.Fatalf("entity expression rejected: %v", err)
	}
}

func TestValidateOrgConfigAcceptsFixtures(t *testing.T) {
	for name, load := range map[string]func() (OrgConfig, error){
		"feragame": LoadFeragameConfigFixture, "second stream": LoadSecondStreamConfigFixture,
	} {
		cfg, err := load()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := ValidateOrgConfig(cfg); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func BenchmarkValidateOrgConfig(b *testing.B) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := ValidateOrgConfig(cfg); err != nil {
			b.Fatal(err)
		}
	}
}

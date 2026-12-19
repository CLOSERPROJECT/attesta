package org

import (
	"strings"
	"testing"
)

func TestBindThenMintManyUsesReshapedDollar(t *testing.T) {
	domain := EmptyDomain()
	putKind(&domain, "container", EntityMap{})
	got, err := RunTransform(domain, RunTransformInput{
		JobInstanceID: "1st",
		Facts: map[string]any{
			"sourceLotId": "L1",
			"glass": []any{
				map[string]any{"weight": 10.0},
				map[string]any{"weight": nil},
			},
			"plastic": []any{
				map[string]any{"weight": 4.5},
			},
		},
		Catalogs: map[string]any{
			"materials": []any{
				map[string]any{"key": "glass", "label": "Glass"},
				map[string]any{"key": "plastic", "label": "Plastic"},
			},
		},
		Today:    "2026-10-29",
		Entities: map[string]EntityKindSpec{"container": {Number: &EntityNumbering{ID: "'C-' & $string($n)"}}},
		Transform: []any{
			map[string]any{
				"op": "bind",
				"expr": `(
  $rows := $reduce($catalogs.materials, function($acc, $m){(
    $arr := $lookup($, $m.key) ? $lookup($, $m.key) : [];
    $type($arr) != "array" ? $acc : $append($acc, $map(
      $arr[$type(weight)="number" and weight > 0],
      function($r){{"weight": $r.weight, "material": $m.label}}
    ))
  )}, []);
  {"sourceLotId": sourceLotId, "rows": $rows}
)`,
			},
			map[string]any{
				"op":     "mintMany",
				"entity": "container",
				"count":  "$count($.rows)",
				"set": map[string]any{
					"weight":      "$.rows[$index].weight",
					"material":    "$.rows[$index].material",
					"sourceLotId": "$.sourceLotId",
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Request.Ops) != 2 {
		t.Fatalf("ops = %#v", got.Request.Ops)
	}
	m0 := got.Request.Ops[0].(MintOp)
	if m0.Number == nil || m0.Number.N != 1 || m0.Number.Bucket != "" {
		t.Fatalf("mint0 number = %#v, want the plant-wide counter's first number", m0.Number)
	}
	if m0.ID != "C-1" || m0.Set["material"] != "Glass" || m0.Set["weight"] != 10.0 || m0.Set["sourceLotId"] != "L1" {
		t.Fatalf("mint0 = %#v", m0)
	}
	m1 := got.Request.Ops[1].(MintOp)
	if m1.Number == nil || m1.Number.N != 2 {
		t.Fatalf("mint1 number = %#v", m1.Number)
	}
	if m1.ID != "C-2" || m1.Set["material"] != "Plastic" || m1.Set["weight"] != 4.5 {
		t.Fatalf("mint1 = %#v", m1)
	}
	// Prep facts stay on the request; bind only reshapes `$` for later ops.
	if _, has := got.Request.Facts["rows"]; has {
		t.Fatalf("request facts must stay prep input, got %#v", got.Request.Facts)
	}
}

func TestBindThenMintAndPatch(t *testing.T) {
	domain := EmptyDomain()
	putKind(&domain, "lot", EntityMap{"L1": {"client": "NO"}})
	got, err := RunTransform(domain, RunTransformInput{
		Facts:    map[string]any{"rawClient": "SU", "note": "n"},
		Entities: map[string]EntityKindSpec{"lot": {}},
		Transform: []any{
			map[string]any{"op": "bind", "expr": `{"client": rawClient, "id": "L2"}`},
			map[string]any{
				"op": "mint", "entity": "lot", "id": "$.id", "as": "lot",
				"set": map[string]any{"client": "$.client"},
			},
			map[string]any{
				"op": "patch", "entity": "lot", "id": `"L1"`,
				"set": map[string]any{"client": "$.client"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Request.Ops) != 2 {
		t.Fatalf("ops = %#v", got.Request.Ops)
	}
	mint := got.Request.Ops[0].(MintOp)
	if mint.ID != "L2" || mint.Set["client"] != "SU" {
		t.Fatalf("mint = %#v", mint)
	}
	patch := got.Request.Ops[1].(PatchOp)
	if patch.ID != "L1" || patch.Set["client"] != "SU" {
		t.Fatalf("patch = %#v", patch)
	}
}

func TestBindErrorsSurfaceAsTransformErrors(t *testing.T) {
	_, err := parseTransformOps([]any{map[string]any{"op": "bind"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "bind requires expr") {
		t.Fatalf("missing expr = %v", err)
	}
	_, err = parseTransformOps([]any{map[string]any{"op": "bind", "expr": "   "}}, nil)
	if err == nil {
		t.Fatal("blank expr")
	}

	_, err = RunTransform(EmptyDomain(), RunTransformInput{
		Facts:     map[string]any{},
		Transform: []any{map[string]any{"op": "bind", "expr": "1+"}},
	})
	var te TransformError
	if err == nil || !asTransformError(err, &te) || te.Kind != "jsonata" {
		t.Fatalf("bad expr = %v", err)
	}

	_, err = RunTransform(EmptyDomain(), RunTransformInput{
		Facts:     map[string]any{},
		Transform: []any{map[string]any{"op": "bind", "expr": "missing.path"}},
	})
	if err == nil || !asTransformError(err, &te) || te.Kind != "type" {
		t.Fatalf("undefined bind = %v", err)
	}

	_, err = parseTransformOps([]any{map[string]any{"op": "fly"}}, nil)
	if err == nil || !asTransformError(err, &te) || te.Kind != "unsupported-op" || te.Op != "fly" {
		t.Fatalf("unsupported = %v", err)
	}
}

func asTransformError(err error, dest *TransformError) bool {
	if err == nil {
		return false
	}
	te, ok := err.(TransformError)
	if !ok {
		return false
	}
	*dest = te
	return true
}

func lotNumbering() map[string]EntityKindSpec {
	return map[string]EntityKindSpec{
		"lot": {
			Fields: []string{"client", "seq"},
			Number: &EntityNumbering{
				Bucket: "client & '/' & $day",
				Field:  "seq",
				ID:     "client & '-' & $yymmdd & '-' & $string($n)",
			},
		},
		"pallet": {},
	}
}

func TestNumberedMintTakesNextNumberOfItsBucketAndAliasSeesIt(t *testing.T) {
	domain := EmptyDomain()
	setCounter(&domain, "lot", "CO/2026-10-29", 4)
	setCounter(&domain, "lot", "SU/2026-10-29", 9)
	got, err := RunTransform(domain, RunTransformInput{
		Facts:    map[string]any{"client": "CO"},
		Today:    "2026-10-29",
		Entities: lotNumbering(),
		Transform: []any{
			map[string]any{"op": "mint", "entity": "lot", "as": "lot", "set": map[string]any{"client": "$.client"}},
			map[string]any{"op": "mint", "entity": "lot", "set": map[string]any{"client": `"SU"`}},
			map[string]any{"op": "mint", "entity": "lot", "set": map[string]any{"client": `"NEW"`}},
			map[string]any{"op": "mint", "entity": "pallet", "id": `$lot.id & "." & $string($lot.seq)`, "set": map[string]any{"lotId": "$lot.id"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		id     string
		bucket string
		n      int64
	}{{"CO-261029-5", "CO/2026-10-29", 5}, {"SU-261029-10", "SU/2026-10-29", 10}, {"NEW-261029-1", "NEW/2026-10-29", 1}}
	for i, w := range want {
		mint := got.Request.Ops[i].(MintOp)
		if mint.ID != w.id || mint.Number == nil || mint.Number.Bucket != w.bucket || mint.Number.N != w.n {
			t.Fatalf("mint %d = %#v (number %#v), want %+v", i, mint, mint.Number, w)
		}
		if mint.Set["seq"] != float64(w.n) {
			t.Fatalf("mint %d seq = %#v, want the number as a fact", i, mint.Set["seq"])
		}
	}
	pallet := got.Request.Ops[3].(MintOp)
	if pallet.ID != "CO-261029-5.5" || pallet.Number != nil || pallet.Set["lotId"] != "CO-261029-5" {
		t.Fatalf("pallet = %#v, want the alias to see the assigned id and field", pallet)
	}
	if domain.Counters["lot"]["CO/2026-10-29"] != 4 {
		t.Fatalf("RunTransform must not change its input Domain: %#v", domain.Counters)
	}
}

func TestNumberedMintManyNumbersInOrder(t *testing.T) {
	got, err := RunTransform(EmptyDomain(), RunTransformInput{
		Facts:    map[string]any{},
		Today:    "2026-10-29",
		Entities: map[string]EntityKindSpec{"lot": {Number: &EntityNumbering{Bucket: "$day", ID: "$yymmdd & '-' & $string($n)"}}},
		Transform: []any{
			map[string]any{"op": "mintMany", "entity": "lot", "count": "3", "set": map[string]any{"i": "$index"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"261029-1", "261029-2", "261029-3"} {
		mint := got.Request.Ops[i].(MintOp)
		if mint.ID != id || mint.Number.N != int64(i+1) || mint.Set["i"] != i {
			t.Fatalf("mint %d = %#v", i, mint)
		}
	}
}

func TestNumberedMintErrors(t *testing.T) {
	mint := func(set map[string]any) []any {
		return []any{map[string]any{"op": "mint", "entity": "lot", "set": set}}
	}
	tests := []struct {
		name     string
		today    string
		entities map[string]EntityKindSpec
		facts    map[string]any
		set      map[string]any
		want     string
	}{
		{"no plant day", "", lotNumbering(), nil, map[string]any{"client": `"CO"`}, "needs a plant day"},
		{"bucket undefined", "2026-10-29", map[string]EntityKindSpec{"lot": {Number: &EntityNumbering{Bucket: "client", ID: "$string($n)"}}}, nil, map[string]any{}, "number bucket must evaluate to a non-empty string"},
		{"id undefined", "2026-10-29", map[string]EntityKindSpec{"lot": {Number: &EntityNumbering{ID: "missing"}}}, nil, map[string]any{}, "number id must evaluate to a non-empty string"},
		{"id does not evaluate", "2026-10-29", map[string]EntityKindSpec{"lot": {Number: &EntityNumbering{ID: "$number('x')"}}}, nil, map[string]any{}, "jsonata"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := RunTransform(EmptyDomain(), RunTransformInput{
				Facts: map[string]any{}, Today: tc.today, Entities: tc.entities, Transform: mint(tc.set),
			})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestNumberedMintDayFreeKindNeedsNoPlantDay(t *testing.T) {
	got, err := RunTransform(EmptyDomain(), RunTransformInput{
		Facts:    map[string]any{},
		Today:    "",
		Entities: map[string]EntityKindSpec{"container": {Number: &EntityNumbering{ID: "'C-' & $string($n)"}}},
		Transform: []any{
			map[string]any{"op": "mint", "entity": "container", "set": map[string]any{}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if mint := got.Request.Ops[0].(MintOp); mint.ID != "C-1" {
		t.Fatalf("mint = %#v, want C-1", mint)
	}
}

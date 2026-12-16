package org

import (
	"reflect"
	"testing"
)

func TestParseReadDefSort(t *testing.T) {
	def, err := parseReadDef(map[string]any{"entity": "pallet", "key": "id"})
	if err != nil {
		t.Fatal(err)
	}
	if def.Sort != readSortLex {
		t.Fatalf("omitted sort = %q, want lex", def.Sort)
	}
	def, err = parseReadDef(map[string]any{"entity": "pallet", "key": "id", "sort": "lex"})
	if err != nil || def.Sort != readSortLex {
		t.Fatalf("lex = %#v %v", def, err)
	}
	def, err = parseReadDef(map[string]any{"entity": "pallet", "key": "id", "sort": "natural"})
	if err != nil || def.Sort != readSortNatural {
		t.Fatalf("natural = %#v %v", def, err)
	}
	if _, err := parseReadDef(map[string]any{"entity": "pallet", "key": "id", "sort": "numeric"}); err == nil {
		t.Fatal("expected invalid sort error")
	}
	if _, err := parseReadDef(map[string]any{"entity": "pallet", "key": "id", "sort": true}); err == nil {
		t.Fatal("expected non-string sort error")
	}
}

func TestResolveReadSortNaturalVsLex(t *testing.T) {
	domain := domainFromKinds(map[string]EntityMap{
		"pallet": {
			"L1.1":  {"lotId": "L1"},
			"L1.2":  {"lotId": "L1"},
			"L1.10": {"lotId": "L1"},
			"L1.11": {"lotId": "L1"},
			"L1.3":  {"lotId": "L1"},
			"L2.1":  {"lotId": "L2"},
		},
	})
	ev := newExprDomain(domain, nil, "")
	where := `lotId = $instance.id`

	lex, err := ev.resolveRead(ReadDef{Entity: "pallet", Where: where, Key: "id", Sort: readSortLex}, "L1", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	wantLex := []string{"L1.1", "L1.10", "L1.11", "L1.2", "L1.3"}
	if !reflect.DeepEqual(lex, wantLex) {
		t.Fatalf("lex = %#v, want %#v", lex, wantLex)
	}

	natural, err := ev.resolveRead(ReadDef{Entity: "pallet", Where: where, Key: "id", Sort: readSortNatural}, "L1", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	wantNatural := []string{"L1.1", "L1.2", "L1.3", "L1.10", "L1.11"}
	if !reflect.DeepEqual(natural, wantNatural) {
		t.Fatalf("natural = %#v, want %#v", natural, wantNatural)
	}

	// Generic path (extra where clause) must match hot-path natural order.
	generic, err := ev.resolveRead(ReadDef{
		Entity: "pallet",
		Where:  `lotId = $instance.id and $exists(lotId)`,
		Key:    "id",
		Sort:   readSortNatural,
	}, "L1", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(generic, wantNatural) {
		t.Fatalf("generic natural = %#v, want %#v", generic, wantNatural)
	}

	omitted, err := ev.resolveRead(ReadDef{Entity: "pallet", Where: where, Key: "id"}, "L1", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(omitted, wantLex) {
		t.Fatalf("omitted sort = %#v, want lex %#v", omitted, wantLex)
	}
}

func TestResolveReadNaturalSuffixEdges(t *testing.T) {
	domain := domainFromKinds(map[string]EntityMap{
		"pallet": {
			"L1.10": {"lotId": "L1"},
			"L1.2":  {"lotId": "L1"},
			"A.1":   {"lotId": "X"},
			"B.1":   {"lotId": "X"},
			"plain": {"lotId": "Y"},
			"z.1":   {"lotId": "Y"},
		},
	})
	ev := newExprDomain(domain, nil, "")

	got, err := ev.resolveRead(ReadDef{Entity: "pallet", Where: `lotId = $instance.id`, Key: "id", Sort: readSortNatural}, "L1", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"L1.2", "L1.10"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("suffix numeric = %#v, want %#v", got, want)
	}

	got, err = ev.resolveRead(ReadDef{Entity: "pallet", Where: `lotId = $instance.id`, Key: "id", Sort: readSortNatural}, "X", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"A.1", "B.1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("equal suffix lex tie-break = %#v, want %#v", got, want)
	}

	got, err = ev.resolveRead(ReadDef{Entity: "pallet", Where: `lotId = $instance.id`, Key: "id", Sort: readSortNatural}, "Y", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"plain", "z.1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("non-numeric vs numeric lex fallback = %#v, want %#v", got, want)
	}
}

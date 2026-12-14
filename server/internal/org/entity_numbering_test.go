package org

import (
	"reflect"
	"strings"
	"testing"
)

func TestPreviewEntityNumberDoesNotReserve(t *testing.T) {
	counters := map[string]map[string]int64{
		"lot": {"CO/2026-10-29": 2, "SU/2026-10-29": 7},
	}
	spec := EntityNumbering{Bucket: "client & '/' & $day", ID: "client & '-' & $string($n)"}
	before := map[string]map[string]int64{"lot": {"CO/2026-10-29": 2, "SU/2026-10-29": 7}}

	got, err := PreviewEntityNumber(counters, "lot", spec, map[string]any{"client": "CO"}, "2026-10-29")
	if err != nil || got != (EntityNumber{Bucket: "CO/2026-10-29", N: 3}) {
		t.Fatalf("CO preview = %#v err=%v, want bucket CO/… n=3", got, err)
	}
	got, err = PreviewEntityNumber(counters, "lot", spec, map[string]any{"client": "DA"}, "2026-10-29")
	if err != nil || got != (EntityNumber{Bucket: "DA/2026-10-29", N: 1}) {
		t.Fatalf("new bucket preview = %#v err=%v, want n=1", got, err)
	}
	got, err = PreviewEntityNumber(counters, "lot", spec, map[string]any{"client": "CO"}, "2026-10-30")
	if err != nil || got != (EntityNumber{Bucket: "CO/2026-10-30", N: 1}) {
		t.Fatalf("new day preview = %#v err=%v, want n=1", got, err)
	}
	if !reflect.DeepEqual(counters, before) {
		t.Fatalf("preview reserved counters: %#v", counters)
	}
}

func TestPreviewEntityNumberPlantWideBucket(t *testing.T) {
	counters := map[string]map[string]int64{"container": {"": 4}}
	got, err := PreviewEntityNumber(counters, "container", EntityNumbering{ID: "'C-' & $string($n)"}, map[string]any{}, "2026-10-29")
	if err != nil || got != (EntityNumber{Bucket: "", N: 5}) {
		t.Fatalf("plant-wide preview = %#v err=%v, want n=5", got, err)
	}
	got, err = PreviewEntityNumber(map[string]map[string]int64{}, "container", EntityNumbering{ID: "'C-' & $string($n)"}, map[string]any{}, "2026-10-29")
	if err != nil || got != (EntityNumber{Bucket: "", N: 1}) {
		t.Fatalf("empty counters preview = %#v err=%v, want n=1", got, err)
	}
}

func TestAssignEntityNumberReservesAndFormats(t *testing.T) {
	working := EmptyDomain()
	setCounter(&working, "lot", "CO/2026-10-29", 4)
	spec := EntityNumbering{
		Bucket: "client & '/' & $day",
		Field:  "seq",
		ID:     "client & '-' & $yymmdd & '-' & $string($n)",
	}
	facts := map[string]any{"client": "CO"}
	id, number, err := assignEntityNumber(&working, "lot", spec, facts, "2026-10-29")
	if err != nil {
		t.Fatal(err)
	}
	if id != "CO-261029-5" || number == nil || *number != (EntityNumber{Bucket: "CO/2026-10-29", N: 5}) {
		t.Fatalf("assign = id %q number %#v", id, number)
	}
	if facts["seq"] != float64(5) || working.Counters["lot"]["CO/2026-10-29"] != 5 {
		t.Fatalf("facts/counters after assign = facts %#v counters %#v", facts, working.Counters)
	}
}

func TestPreviewAndAssignShareBucketResolution(t *testing.T) {
	spec := EntityNumbering{Bucket: "client & '/' & $day", ID: "$string($n)"}
	facts := map[string]any{"client": "CO"}
	day := "2026-10-29"
	preview, err := PreviewEntityNumber(nil, "lot", spec, facts, day)
	if err != nil {
		t.Fatal(err)
	}
	working := EmptyDomain()
	_, assigned, err := assignEntityNumber(&working, "lot", spec, facts, day)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Bucket != assigned.Bucket || preview.N != assigned.N {
		t.Fatalf("preview %#v vs assign %#v, want the same bucket and N before reserve races", preview, assigned)
	}
}

func TestNumberPreviewForChromeCopiesLast(t *testing.T) {
	last := map[string]int64{"CO/2026-10-29": 1}
	got := numberPreviewForChrome(EntityNumbering{Bucket: "client & '/' & $day", ID: "$string($n)"}, last)
	if got.Bucket != "client & '/' & $day" || !reflect.DeepEqual(got.Last, last) {
		t.Fatalf("preview = %#v", got)
	}
	got.Last["CO/2026-10-29"] = 99
	if last["CO/2026-10-29"] != 1 {
		t.Fatal("numberPreviewForChrome must copy last")
	}
}

func TestPreviewEntityNumberErrors(t *testing.T) {
	_, err := PreviewEntityNumber(nil, "lot", EntityNumbering{Bucket: "client", ID: "$string($n)"}, map[string]any{}, "2026-10-29")
	if err == nil || !strings.Contains(err.Error(), "number bucket must evaluate to a non-empty string") {
		t.Fatalf("err = %v", err)
	}
	_, err = PreviewEntityNumber(nil, "lot", EntityNumbering{ID: "$string($n)"}, map[string]any{}, "")
	if err == nil || !strings.Contains(err.Error(), "needs a plant day") {
		t.Fatalf("err = %v", err)
	}
}

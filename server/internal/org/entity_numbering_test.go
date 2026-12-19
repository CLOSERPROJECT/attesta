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

func TestNumberingForChromePeeksNextWithoutReserving(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	domain := EmptyDomain()
	setCounter(&domain, "lot", "CO/2026-10-29", 2)
	chrome := []ChromeRule{{ID: "progressiveNumber", Kind: "readonly", Expr: "$next.lot"}}
	before := map[string]map[string]int64{"lot": {"CO/2026-10-29": 2}}

	got := peekChrome(cfg, chrome, domain, map[string]any{"client": "CO"}, "2026-10-29")
	if !reflect.DeepEqual(got, map[string]int64{"lot": 3}) {
		t.Fatalf("numbering = %#v, want lot→3", got)
	}
	if !reflect.DeepEqual(domain.Counters, before) {
		t.Fatalf("peek reserved counters: %#v", domain.Counters)
	}
	// Missing client still peeks a bucket (JSONata concatenates); not the CO counter.
	if got := peekChrome(cfg, chrome, domain, map[string]any{}, "2026-10-29"); !reflect.DeepEqual(got, map[string]int64{"lot": 1}) {
		t.Fatalf("draft without client = %#v, want lot→1 for a fresh bucket", got)
	}
	if got := peekChrome(cfg, chrome, domain, map[string]any{"client": "CO"}, ""); got == nil || len(got) != 0 {
		t.Fatalf("missing plant day with $next chrome = %#v, want empty non-nil map", got)
	}
	strictCfg := OrgConfig{Domain: DomainConfig{Entities: map[string]EntityKindSpec{
		"lot": {Number: &EntityNumbering{Bucket: "client", ID: "$string($n)"}},
	}}}
	if got := peekChrome(strictCfg, chrome, domain, map[string]any{}, "2026-10-29"); got == nil || len(got) != 0 {
		t.Fatalf("bucket expr that fails with $next chrome = %#v, want empty non-nil map", got)
	}
	plantWide := []ChromeRule{{ID: "n", Kind: "readonly", Expr: "$next.container"}}
	if got := peekChrome(cfg, plantWide, EmptyDomain(), map[string]any{}, "2026-10-29"); !reflect.DeepEqual(got, map[string]int64{"container": 1}) {
		t.Fatalf("plant-wide numbering = %#v, want container→1", got)
	}
}

func TestPreviewEntityNumberErrors(t *testing.T) {
	_, err := PreviewEntityNumber(nil, "lot", EntityNumbering{Bucket: "client", ID: "$string($n)"}, map[string]any{}, "2026-10-29")
	if err == nil || !strings.Contains(err.Error(), "number bucket must evaluate to a non-empty string") {
		t.Fatalf("err = %v", err)
	}
	_, err = PreviewEntityNumber(nil, "lot", EntityNumbering{ID: "$yymmdd & $string($n)"}, map[string]any{}, "")
	if err == nil || !strings.Contains(err.Error(), "needs a plant day") {
		t.Fatalf("err = %v", err)
	}
}

func TestNumberingForTaskDraftRePeeksBucket(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	domain := EmptyDomain()
	setCounter(&domain, "lot", "CO/2026-10-29", 2)
	day := "2026-10-29"

	seeded, err := NumberingForTaskDraft(cfg, domain, "intake", "register", map[string]any{}, day)
	if err != nil || !reflect.DeepEqual(seeded, map[string]int64{"lot": 1}) {
		t.Fatalf("empty draft = %#v err=%v, want lot→1", seeded, err)
	}
	co, err := NumberingForTaskDraft(cfg, domain, "intake", "register", map[string]any{"client": "CO"}, day)
	if err != nil || !reflect.DeepEqual(co, map[string]int64{"lot": 3}) {
		t.Fatalf("client CO = %#v err=%v, want lot→3", co, err)
	}
	da, err := NumberingForTaskDraft(cfg, domain, "intake", "register", map[string]any{"client": "DA"}, day)
	if err != nil || !reflect.DeepEqual(da, map[string]int64{"lot": 1}) {
		t.Fatalf("client DA = %#v err=%v, want lot→1", da, err)
	}
	if working := domain.Counters["lot"]["CO/2026-10-29"]; working != 2 {
		t.Fatalf("re-peek reserved counter: %d", working)
	}
	none, err := NumberingForTaskDraft(cfg, domain, "intake", "weightCheck", map[string]any{"client": "CO"}, day)
	if err != nil || none != nil {
		t.Fatalf("task without $next = %#v err=%v, want nil", none, err)
	}
}

func TestPreviewEntityNumberDayFreeKindNeedsNoDay(t *testing.T) {
	counters := map[string]map[string]int64{"container": {"": 4}}
	got, err := PreviewEntityNumber(counters, "container", EntityNumbering{ID: "'C-' & $string($n)"}, map[string]any{}, "")
	if err != nil || got != (EntityNumber{Bucket: "", N: 5}) {
		t.Fatalf("day-free preview = %#v err=%v, want n=5", got, err)
	}
}

func TestAssignEntityNumberDayFreeKindNeedsNoDay(t *testing.T) {
	working := EmptyDomain()
	id, number, err := assignEntityNumber(&working, "container", EntityNumbering{ID: "'C-' & $string($n)"}, map[string]any{}, "")
	if err != nil || id != "C-1" || number == nil || number.N != 1 {
		t.Fatalf("id = %q number = %#v err = %v, want C-1", id, number, err)
	}
	if working.Counters["container"][""] != 1 {
		t.Fatalf("counters = %#v, want container[\"\"] = 1", working.Counters)
	}
}

func peekChrome(cfg OrgConfig, rules []ChromeRule, domain Domain, draft map[string]any, day string) map[string]int64 {
	return taskChrome{cfg: cfg, rules: rules}.peekNumbering(domain, draft, day)
}

package org

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func historyInlineCfg() OrgConfig {
	cfg := validHistoryCfg()
	cfg.Timezone = "Europe/Rome"
	return cfg
}

func historyDomainLockedOpenTruck() Domain {
	rome := mustLoc("Europe/Rome")
	// 2026-03-11 23:30 Rome = still 11 Mar plant day; UTC is already 12 Mar.
	created := time.Date(2026, 3, 11, 23, 30, 0, 0, rome)
	d := EmptyDomain()
	putKind(&d, "lot", EntityMap{
		"L1": {"locked": true, "truckId": "T1", "netWeight": 100.0},
		"L2": {"locked": true, "truckId": "T1", "netWeight": 50.0},
		"L3": {"locked": false, "truckId": "T2", "netWeight": 80.0},
		"L4": {"locked": true, "truckId": "T2", "netWeight": 20.0},
	})
	putKind(&d, "pallet", EntityMap{
		"P1": {"lotId": "L1", "weight": 10.0},
		"P2": {"lotId": "L1", "weight": 10.0},
		"P3": {"lotId": "L2", "weight": 10.0},
		"P4": {"lotId": "L4", "weight": 10.0},
	})
	putKind(&d, "container", EntityMap{
		"C1": {"sourceLotId": "L1", "weight": 30.0, "material": "glass"},
		"C2": {"sourceLotId": "L1", "weight": 10.0, "material": "alu"},
		"C3": {"sourceLotId": "L2", "weight": 5.0, "material": "glass"},
		"C4": {"sourceLotId": "L4", "weight": 1.0, "material": "glass"},
	})
	d.EntityMeta = map[string]map[string]EntityMeta{
		"lot": {
			"L1": {CreatedAt: created},
			"L2": {CreatedAt: created},
			"L3": {CreatedAt: created},
			"L4": {CreatedAt: created.Add(24 * time.Hour)},
		},
		"pallet": {
			"P1": {CreatedAt: created},
			"P2": {CreatedAt: created},
			"P3": {CreatedAt: created},
			"P4": {CreatedAt: created.Add(24 * time.Hour)},
		},
		"container": {
			"C1": {CreatedAt: created},
			"C2": {CreatedAt: created},
			"C3": {CreatedAt: created},
			"C4": {CreatedAt: created.Add(24 * time.Hour)},
		},
	}
	d.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T1", Label: "Truck 1"},
		{JobID: "intake", ID: "T2", Label: "Truck 2"},
	}
	stampRefs(&d, validHistoryCfg().Domain.Entities)
	return d
}

// stampRefs gives every entity the refs its kind declares, as a Commit would.
func stampRefs(d *Domain, kinds map[string]EntityKindSpec) {
	for kind, byID := range d.Entities {
		for id, facts := range byID {
			setEntityRefs(d, kind, id, kinds[kind].refValues(facts))
		}
	}
}

func mustLoc(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// historyStore puts domain into a memory store under a synthetic scope.
func historyStore(t *testing.T, domain Domain) (DomainStore, Scope) {
	t.Helper()
	store := NewMemoryDomainStore()
	scope := Scope{Org: "synth", Stream: "pv-recovery"}
	if err := store.Put(t.Context(), scope, domain); err != nil {
		t.Fatal(err)
	}
	return store, scope
}

func historyRowIDs(h History) []string {
	out := make([]string, len(h.Rows))
	for i, r := range h.Rows {
		out[i] = r.EntityID
	}
	return out
}

func historyRowMeasure(r HistoryRow, key string) MeasureValue {
	for _, m := range r.Measures {
		if m.Key == key {
			return m
		}
	}
	return MeasureValue{Value: -1}
}

func historyNow() time.Time { return time.Date(2026, 3, 12, 15, 0, 0, 0, mustLoc("Europe/Rome")) }

func TestPresentHistoryAbsentEmpty(t *testing.T) {
	cfg := historyInlineCfg()
	cfg.Stream.History = nil
	store, scope := historyStore(t, historyDomainLockedOpenTruck())
	got, err := PresentHistory(t.Context(), store, nil, cfg, scope, HistoryQuery{}, historyNow())
	if err != nil || len(got.Rows) != 0 || got.Totals != nil {
		t.Fatalf("absent history = %#v err=%v", got, err)
	}
	nilStore, err := PresentHistory(t.Context(), nil, nil, historyInlineCfg(), Scope{}, HistoryQuery{}, historyNow())
	if err != nil || len(nilStore.Rows) != 0 || nilStore.Query.Rows != HistoryRowsPageSize || nilStore.Query.View != HistoryViewTotals {
		t.Fatalf("nil store = %#v err=%v, want the resolved query and no rows", nilStore, err)
	}
}

// historyReaderOnly fails to compile if PresentHistory asks for more than entity reads.
type historyReaderOnly struct{ DomainEntityReader }

func TestPresentHistoryNeedsOnlyEntityReader(t *testing.T) {
	store, scope := historyStore(t, historyDomainLockedOpenTruck())
	got, err := PresentHistory(t.Context(), historyReaderOnly{store}, nil, historyInlineCfg(), scope, HistoryQuery{}, historyNow())
	if err != nil || got.Totals == nil {
		t.Fatalf("reader-only History = %#v err=%v, want totals", got, err)
	}
}

func TestPresentHistoryRowsNewestFirstPaged(t *testing.T) {
	cfg := historyInlineCfg()
	store, scope := historyStore(t, historyDomainLockedOpenTruck())
	got, err := PresentHistory(t.Context(), store, nil, cfg, scope, HistoryQuery{View: HistoryViewRows}, historyNow())
	if err != nil {
		t.Fatal(err)
	}
	// L4 is a day newer; L1 and L2 tie on creation time, so the greater id comes first.
	if ids := historyRowIDs(got); strings.Join(ids, ",") != "L4,L2,L1" || got.More {
		t.Fatalf("rows = %v more = %v, want L4,L2,L1 and no more", ids, got.More)
	}
	first, err := PresentHistory(t.Context(), store, nil, cfg, scope, HistoryQuery{View: HistoryViewRows, Rows: 2}, historyNow())
	if err != nil {
		t.Fatal(err)
	}
	if ids := historyRowIDs(first); strings.Join(ids, ",") != "L4,L2" || !first.More {
		t.Fatalf("first page = %v more = %v, want L4,L2 and more", ids, first.More)
	}
	if first.Query.Rows != 2 {
		t.Fatalf("resolved rows = %d", first.Query.Rows)
	}
	capped, err := PresentHistory(t.Context(), store, nil, cfg, scope, HistoryQuery{View: HistoryViewRows, Rows: 10_000}, historyNow())
	if err != nil {
		t.Fatal(err)
	}
	if capped.Query.Rows != HistoryRowsCap {
		t.Fatalf("rows = %d, want the cap %d", capped.Query.Rows, HistoryRowsCap)
	}
}

func TestPresentHistoryRowsPagePastTheStorePage(t *testing.T) {
	cfg := historyInlineCfg()
	rome := mustLoc("Europe/Rome")
	d := EmptyDomain()
	lots := EntityMap{}
	d.EntityMeta = map[string]map[string]EntityMeta{"lot": {}}
	start := time.Date(2026, 3, 1, 8, 0, 0, 0, rome)
	for i := range 130 {
		id := fmt.Sprintf("L%03d", i)
		// Every third lot is still open, so a page of the store holds fewer closed roots.
		lots[id] = map[string]any{"locked": i%3 != 0, "truckId": "T1", "netWeight": 1.0}
		d.EntityMeta["lot"][id] = EntityMeta{CreatedAt: start.Add(time.Duration(i) * time.Minute)}
	}
	putKind(&d, "lot", lots)
	stampRefs(&d, cfg.Domain.Entities)
	store, scope := historyStore(t, d)
	got, err := PresentHistory(t.Context(), store, nil, cfg, scope, HistoryQuery{View: HistoryViewRows, Rows: 60}, historyNow())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rows) != 60 || !got.More {
		t.Fatalf("rows = %d more = %v, want 60 and more", len(got.Rows), got.More)
	}
	// Every third lot (L129, L126, ...) is open; the pages skip them.
	if ids := historyRowIDs(got)[:3]; strings.Join(ids, ",") != "L128,L127,L125" {
		t.Fatalf("rows start at %v, want L128,L127,L125", ids)
	}
}

func TestPresentHistoryRowsSkipsOpenRoots(t *testing.T) {
	cfg := historyInlineCfg()
	store, scope := historyStore(t, historyDomainLockedOpenTruck())
	got, err := PresentHistory(t.Context(), store, nil, cfg, scope, HistoryQuery{View: HistoryViewRows}, historyNow())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range got.Rows {
		if row.EntityID == "L3" {
			t.Fatalf("unlocked L3 must be omitted, got %v", historyRowIDs(got))
		}
	}
	byID := map[string]HistoryRow{}
	for _, row := range got.Rows {
		byID[row.EntityID] = row
	}
	// 23:30 Rome on 11 Mar is already 12 Mar in UTC, but the plant day is the 11th.
	if byID["L1"].Day != "2026-03-11" || byID["L4"].Day != "2026-03-12" {
		t.Fatalf("days = %q %q, want the plant days 2026-03-11 and 2026-03-12", byID["L1"].Day, byID["L4"].Day)
	}
	l1 := byID["L1"]
	if net := historyRowMeasure(l1, "netto"); net.Value != 100 || net.Label != "Netto" || net.Unit != MeasureUnitKg {
		t.Fatalf("L1 netto = %+v", net)
	}
	rec := historyRowMeasure(l1, "recuperato")
	if rec.Value != 40 || len(rec.Slices) != 2 || rec.Slices[0].Key != "glass" || rec.Slices[0].Share != 0.75 || rec.Slices[1].Palette != "teal" {
		t.Fatalf("L1 recuperato = %+v", rec)
	}
	if resa := historyRowMeasure(l1, "resa"); resa.Value != 0.4 || !resa.Defined {
		t.Fatalf("L1 resa = %+v", resa)
	}
}

func TestPresentHistoryRowRatioOverZeroIsUndefined(t *testing.T) {
	cfg := historyInlineCfg()
	domain := EmptyDomain()
	putKind(&domain, "lot", EntityMap{"L0": {"locked": true, "truckId": "T1", "netWeight": 0.0}})
	domain.EntityMeta = map[string]map[string]EntityMeta{
		"lot": {"L0": {CreatedAt: time.Date(2026, 3, 11, 12, 0, 0, 0, mustLoc("Europe/Rome"))}},
	}
	store, scope := historyStore(t, domain)
	got, err := PresentHistory(t.Context(), store, nil, cfg, scope, HistoryQuery{View: HistoryViewRows}, historyNow())
	if err != nil {
		t.Fatal(err)
	}
	if resa := historyRowMeasure(got.Rows[0], "resa"); resa.Defined || resa.Value != 0 {
		t.Fatalf("ratio over zero = %+v", resa)
	}
}

func TestPresentHistoryNonNumericMeasureIsZero(t *testing.T) {
	cfg := historyInlineCfg()
	cfg.Stream.Measures["notes"] = StreamMeasure{Label: "X", Expr: "$.notes"}
	cfg.Stream.History.Show = []string{"notes"}
	domain := EmptyDomain()
	putKind(&domain, "lot", EntityMap{"L0": {"locked": true, "notes": "n/a"}})
	domain.EntityMeta = map[string]map[string]EntityMeta{
		"lot": {"L0": {CreatedAt: time.Date(2026, 3, 11, 12, 0, 0, 0, mustLoc("Europe/Rome"))}},
	}
	store, scope := historyStore(t, domain)
	got, err := PresentHistory(t.Context(), store, nil, cfg, scope, HistoryQuery{View: HistoryViewRows}, historyNow())
	if err != nil {
		t.Fatal(err)
	}
	if m := historyRowMeasure(got.Rows[0], "notes"); m.Value != 0 || m.Label != "X" {
		t.Fatalf("non-numeric = %+v", got.Rows[0].Measures)
	}
}

func historyTotalsQuery(from, to string) HistoryQuery {
	return HistoryQuery{View: HistoryViewTotals, Range: HistoryRangeCustom, From: from, To: to}
}

func TestPresentHistoryTotalsSumsThenRatio(t *testing.T) {
	cfg := historyInlineCfg()
	store, scope := historyStore(t, historyDomainLockedOpenTruck())
	got, err := PresentHistory(t.Context(), store, nil, cfg, scope, historyTotalsQuery("2026-03-11", "2026-03-12"), historyNow())
	if err != nil {
		t.Fatal(err)
	}
	if got.Count != 3 || len(got.Rows) != 0 {
		t.Fatalf("totals count = %d rows = %d, want the 3 closed lots and no rows", got.Count, len(got.Rows))
	}
	byKey := map[string]MeasureValue{}
	for _, m := range got.Totals {
		byKey[m.Key] = m
	}
	// Closed lots L1 L2 L4: netto 100+50+20, recuperato (30+10)+5+1.
	if byKey["netto"].Value != 170 || byKey["recuperato"].Value != 46 {
		t.Fatalf("totals = %+v", got.Totals)
	}
	if want := 46.0 / 170; byKey["resa"].Value != want {
		t.Fatalf("resa = %v, want the ratio of the sums %v (the mean of row ratios differs)", byKey["resa"].Value, want)
	}

	one, err := PresentHistory(t.Context(), store, nil, cfg, scope, historyTotalsQuery("2026-03-12", "2026-03-12"), historyNow())
	if err != nil {
		t.Fatal(err)
	}
	if one.Count != 1 || one.Totals[0].Value != 20 {
		t.Fatalf("12 Mar totals = %+v count %d, want only L4", one.Totals, one.Count)
	}
}

func TestPresentHistoryTotalsSliceShares(t *testing.T) {
	cfg := historyInlineCfg()
	store, scope := historyStore(t, historyDomainLockedOpenTruck())
	got, err := PresentHistory(t.Context(), store, nil, cfg, scope, historyTotalsQuery("2026-03-11", "2026-03-12"), historyNow())
	if err != nil {
		t.Fatal(err)
	}
	var rec MeasureValue
	for _, m := range got.Totals {
		if m.Key == "recuperato" {
			rec = m
		}
	}
	if len(rec.Slices) != 2 {
		t.Fatalf("recuperato slices = %+v", rec.Slices)
	}
	glass, alu := rec.Slices[0], rec.Slices[1]
	if glass.Key != "glass" || glass.Value != 36 || glass.Share != 36.0/46 || alu.Key != "alu" || alu.Value != 10 {
		t.Fatalf("slices = %+v", rec.Slices)
	}
}

// refKindSpy records which kinds a History read joined, so the test can tell a join the
// measures need from one they do not.
type refKindSpy struct {
	DomainStore
	kinds map[string]bool
}

func (s *refKindSpy) ListEntitiesByRef(ctx context.Context, scope Scope, kind, field string, ids []string) (EntityMap, map[string]EntityMeta, error) {
	s.kinds[kind+"."+field] = true
	return s.DomainStore.ListEntitiesByRef(ctx, scope, kind, field, ids)
}

func TestPresentHistoryLoadsOnlyMeasureJoins(t *testing.T) {
	cfg := historyInlineCfg()
	memory, scope := historyStore(t, historyDomainLockedOpenTruck())
	for _, view := range []string{HistoryViewRows, HistoryViewTotals} {
		spy := &refKindSpy{DomainStore: memory, kinds: map[string]bool{}}
		q := historyTotalsQuery("2026-03-11", "2026-03-12")
		q.View = view
		if _, err := PresentHistory(t.Context(), spy, nil, cfg, scope, q, historyNow()); err != nil {
			t.Fatal(err)
		}
		if len(spy.kinds) != 1 || !spy.kinds["container.sourceLotId"] {
			t.Fatalf("%s joins = %v, want only container.sourceLotId (no pallet)", view, spy.kinds)
		}
	}
	cfg.Stream.History.Show = append(cfg.Stream.History.Show, "bancali")
	spy := &refKindSpy{DomainStore: memory, kinds: map[string]bool{}}
	if _, err := PresentHistory(t.Context(), spy, nil, cfg, scope, HistoryQuery{}, historyNow()); err != nil {
		t.Fatal(err)
	}
	if !spy.kinds["pallet.lotId"] || !spy.kinds["container.sourceLotId"] {
		t.Fatalf("joins with bancali = %v", spy.kinds)
	}
}

func TestPresentHistoryJoinsFollowMeasureVia(t *testing.T) {
	cfg := historyInlineCfg()
	domain := historyDomainLockedOpenTruck()
	domain.Entities["container"]["C5"] = map[string]any{"sourceLotId": "L4", "secondarySourceLotId": "L1", "weight": 2.0, "material": "alu"}
	domain.EntityMeta["container"]["C5"] = EntityMeta{CreatedAt: domain.EntityMeta["container"]["C1"].CreatedAt}
	stampRefs(&domain, cfg.Domain.Entities)
	store, scope := historyStore(t, domain)
	got, err := PresentHistory(t.Context(), store, nil, cfg, scope, HistoryQuery{View: HistoryViewRows}, historyNow())
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]HistoryRow{}
	for _, row := range got.Rows {
		byID[row.EntityID] = row
	}
	// recuperato is via sourceLotId: C5 counts for L4, not for L1 (its secondary lot).
	if rec := historyRowMeasure(byID["L4"], "recuperato"); rec.Value != 3 {
		t.Fatalf("L4 recuperato = %v, want C4 + C5", rec.Value)
	}
	if rec := historyRowMeasure(byID["L1"], "recuperato"); rec.Value != 40 {
		t.Fatalf("L1 recuperato = %v, want 40 without C5", rec.Value)
	}
}

func TestResolveHistoryQueryDefaultsAndPresets(t *testing.T) {
	t.Parallel()
	cfg := historyInlineCfg()
	now := time.Date(2026, 3, 12, 15, 0, 0, 0, mustLoc("Europe/Rome"))

	def := resolveHistoryQuery(cfg, HistoryQuery{}, now)
	if def.View != HistoryViewTotals || def.Range != HistoryRange7Days || def.From != "2026-03-06" || def.To != "2026-03-12" || def.Rows != HistoryRowsPageSize {
		t.Fatalf("defaults = %#v", def)
	}
	for preset, want := range map[string][2]string{
		HistoryRangeToday: {"2026-03-12", "2026-03-12"},
		HistoryRangeMonth: {"2026-03-01", "2026-03-12"},
		HistoryRange7Days: {"2026-03-06", "2026-03-12"},
	} {
		q := resolveHistoryQuery(cfg, HistoryQuery{View: HistoryViewTotals, Range: preset, From: "2020-01-01", To: "2020-01-02"}, now)
		if q.View != HistoryViewTotals || q.From != want[0] || q.To != want[1] {
			t.Fatalf("%s = %#v, want %v (From/To are ignored outside custom)", preset, q, want)
		}
	}
	custom := resolveHistoryQuery(cfg, HistoryQuery{Range: HistoryRangeCustom, From: " 2026-03-01 ", To: "2026-03-04"}, now)
	if custom.From != "2026-03-01" || custom.To != "2026-03-04" {
		t.Fatalf("custom = %#v", custom)
	}
	bad := resolveHistoryQuery(cfg, HistoryQuery{Range: HistoryRangeCustom, From: "2026-03-04", To: "2026-03-01"}, now)
	if bad.Range != HistoryRangeCustom || bad.From != "2026-03-06" || bad.To != "2026-03-12" {
		t.Fatalf("an inverted custom range keeps custom and prefills 7d, got %#v", bad)
	}
	if q := resolveHistoryQuery(cfg, HistoryQuery{Range: "forever", Rows: -3}, now); q.Range != HistoryRange7Days || q.Rows != HistoryRowsPageSize {
		t.Fatalf("unknown range and rows = %#v", q)
	}
	if q := resolveHistoryQuery(cfg, HistoryQuery{Rows: 5000}, now); q.Rows != HistoryRowsCap {
		t.Fatalf("rows = %d, want the cap", q.Rows)
	}

	totalsOnly := historyInlineCfg()
	totalsOnly.Stream.History.Views = &HistoryViews{Totals: &HistoryView{Label: "Periodo"}}
	if q := resolveHistoryQuery(totalsOnly, HistoryQuery{View: HistoryViewRows}, now); q.View != HistoryViewTotals {
		t.Fatalf("an unconfigured view falls to the configured one, got %q", q.View)
	}
	if q := resolveHistoryQuery(cfg, HistoryQuery{View: "bogus"}, now); q.View != HistoryViewTotals {
		t.Fatalf("both views configured and none valid requested opens on totals, got %q", q.View)
	}
	rowsOnly := historyInlineCfg()
	rowsOnly.Stream.History.Views = &HistoryViews{Rows: &HistoryView{Label: "Lotto"}}
	if q := resolveHistoryQuery(rowsOnly, HistoryQuery{}, now); q.View != HistoryViewRows {
		t.Fatalf("rows-only config opens on rows, got %q", q.View)
	}
	if q := resolveHistoryQuery(OrgConfig{}, HistoryQuery{}, now); q.View != "" {
		t.Fatalf("no history, no view: %#v", q)
	}
}

func TestResolveHistoryQueryNoSilentUTC(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 3, 12, 15, 0, 0, 0, time.UTC)
	for _, q := range []HistoryQuery{{}, {From: "bogus", To: "also"}, {Range: HistoryRangeCustom, From: "2026-03-01", To: "2026-03-02"}} {
		got := resolveHistoryQuery(OrgConfig{}, q, now)
		if got.From != "" || got.To != "" {
			t.Fatalf("unbound plant day must not invent a window for %#v, got from=%q to=%q", q, got.From, got.To)
		}
	}
}

type historyPassportSpy struct {
	PassportReader
	calls int
	err   error
}

func (s *historyPassportSpy) Get(ctx context.Context, scope Scope, subjectID string) (DPPRecord, error) {
	s.calls++
	if s.err != nil {
		return DPPRecord{}, s.err
	}
	return s.PassportReader.Get(ctx, scope, subjectID)
}

func TestPresentHistoryReadsPassportLinks(t *testing.T) {
	cfg := historyInlineCfg()
	store, scope := historyStore(t, historyDomainLockedOpenTruck())
	rowsQuery := HistoryQuery{View: HistoryViewRows}

	linkOf := func(h History, id string) HistoryRow {
		for _, row := range h.Rows {
			if row.EntityID == id {
				return row
			}
		}
		t.Fatalf("no row %s in %#v", id, h.Rows)
		return HistoryRow{}
	}

	noLinks, err := PresentHistory(t.Context(), store, nil, cfg, scope, rowsQuery, historyNow())
	if err != nil {
		t.Fatal(err)
	}
	if l1 := linkOf(noLinks, "L1"); l1.StreamInstanceID != "T1" || l1.DigitalLink != "" {
		t.Fatalf("nil reader row = %#v", l1)
	}

	dpps := NewMemoryDPPStore()
	if err := dpps.Create(t.Context(), DPPRecord{
		Org: scope.Org, Stream: scope.Stream, SubjectID: "L1",
		GTIN: "1", Lot: "L1", Serial: "1", DigitalLink: "https://example.test/dl/L1",
		IssuedAt: "2026-03-11T12:00:00Z", Snapshot: map[string]any{},
	}); err != nil {
		t.Fatal(err)
	}
	linked, err := PresentHistory(t.Context(), store, dpps, cfg, scope, rowsQuery, historyNow())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range linked.Rows {
		want := ""
		if row.EntityID == "L1" {
			want = "https://example.test/dl/L1"
		}
		if row.DigitalLink != want {
			t.Fatalf("row %s link = %q, want %q", row.EntityID, row.DigitalLink, want)
		}
	}

	boom := errors.New("passport store down")
	failed, err := PresentHistory(t.Context(), store, &historyPassportSpy{PassportReader: dpps, err: boom}, cfg, scope, rowsQuery, historyNow())
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
	if len(failed.Rows) != len(noLinks.Rows) {
		t.Fatalf("failed read must still return rows: %#v", failed.Rows)
	}
	for _, row := range failed.Rows {
		if row.DigitalLink != "" {
			t.Fatalf("failed read must return no links: %#v", row)
		}
	}

	spy := &historyPassportSpy{PassportReader: dpps}
	if _, err := PresentHistory(t.Context(), store, spy, cfg, scope, historyTotalsQuery("2026-03-11", "2026-03-12"), historyNow()); err != nil {
		t.Fatal(err)
	}
	if spy.calls != 0 {
		t.Fatalf("totals view read %d passports", spy.calls)
	}
}

func TestLoadReferencingUnionsRefsTo(t *testing.T) {
	cfg := historyInlineCfg()
	store := NewMemoryDomainStore()
	scope := Scope{Org: "synth", Stream: "pv-recovery"}
	domain := historyDomainLockedOpenTruck()
	domain.Entities["container"]["C5"] = map[string]any{"sourceLotId": "L4", "secondarySourceLotId": "L1", "weight": 2.0, "material": "alu"}
	domain.EntityMeta["container"]["C5"] = EntityMeta{CreatedAt: domain.EntityMeta["container"]["C1"].CreatedAt}
	stampRefs(&domain, cfg.Domain.Entities)
	if err := store.Put(context.Background(), scope, domain); err != nil {
		t.Fatal(err)
	}
	got, _, err := LoadReferencing(context.Background(), store, cfg.Domain, scope, "container", "lot", "", []string{"L1"})
	if err != nil {
		t.Fatal(err)
	}
	if got["C5"] == nil || got["C1"] == nil || got["C2"] == nil || len(got) != 3 {
		t.Fatalf("union via empty = %#v, want C1 C2 C5", got)
	}
	viaOnly, _, err := LoadReferencing(context.Background(), store, cfg.Domain, scope, "container", "lot", "secondarySourceLotId", []string{"L1"})
	if err != nil {
		t.Fatal(err)
	}
	if viaOnly["C5"] == nil || len(viaOnly) != 1 {
		t.Fatalf("via secondarySourceLotId = %#v, want only C5", viaOnly)
	}
}

func TestHistoryClosedWhenWhileInstanceOpenFeragame(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	seedConfigAndMatrix(t, domains, configs, nil)
	version, err := configs.ActiveVersion(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := configs.Get(t.Context(), FeragameScope(), version)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Stream == nil || cfg.Stream.History == nil {
		t.Fatal("feragame fixture missing stream.history")
	}

	open, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	truckOpen := false
	for _, inst := range open.JobInstances {
		if inst.JobID == "intake" && inst.ID == SeedTruckID {
			truckOpen = true
			break
		}
	}
	if !truckOpen {
		t.Fatalf("seed truck A %s must still be open", SeedTruckID)
	}
	if open.Entities["lot"][SeedLoadCOID] == nil {
		t.Fatalf("locked lot %s missing from Open Domain", SeedLoadCOID)
	}
	if open.Entities["lot"][SeedLoadCOID]["locked"] != true {
		t.Fatalf("lot %s facts = %#v, want locked", SeedLoadCOID, open.Entities["lot"][SeedLoadCOID])
	}

	board, err := ProjectActNow(cfg, open, OperatorIdentity{
		UserID: "logistic", Org: "feragame", Roles: []string{"logistic"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if kind, _, ok := actNowCard(board, SeedTruckID); !ok || kind != ActNowGroupNow {
		t.Fatalf("Act now must still list open work on truck A, got %v in group %q: %#v", ok, kind, board)
	}

	day := "2026-11-02"
	hist, err := PresentHistory(t.Context(), domains, nil, cfg, FeragameScope(), HistoryQuery{
		View: HistoryViewTotals, Range: HistoryRangeCustom, From: day, To: day,
	}, time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if hist.Count == 0 {
		t.Fatalf("totals must count the locked %s while truck A is open: %#v", SeedLoadCOID, hist)
	}
	rows, err := PresentHistory(t.Context(), domains, nil, cfg, FeragameScope(), HistoryQuery{View: HistoryViewRows, Rows: HistoryRowsCap}, time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range rows.Rows {
		if row.EntityID == SeedLoadCOID {
			found = true
			if row.StreamInstanceID != SeedTruckID {
				t.Fatalf("lot row stream instance = %q, want %s", row.StreamInstanceID, SeedTruckID)
			}
		}
	}
	if !found {
		t.Fatalf("History rows missing locked %s: %#v", SeedLoadCOID, historyRowIDs(rows))
	}
}

func TestPresentHistoryNeverReadsOpenDomain(t *testing.T) {
	store, cfg := feragameSpy(t)
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	for _, q := range []HistoryQuery{{View: HistoryViewRows}, {View: HistoryViewTotals}} {
		store.opens, store.lists = 0, 0
		got, err := PresentHistory(t.Context(), store, nil, cfg, FeragameScope(), q, now)
		if err != nil {
			t.Fatal(err)
		}
		if store.opens != 0 || store.lists == 0 {
			t.Fatalf("%q: GetOpen calls = %d, entity list calls = %d, want 0 and more than 0", q.View, store.opens, store.lists)
		}
		if q.View == HistoryViewTotals && got.Count == 0 || q.View == HistoryViewRows && len(got.Rows) == 0 {
			t.Fatalf("%q: empty History: %#v", q.View, got)
		}
	}
}

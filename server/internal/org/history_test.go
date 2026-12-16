package org

import (
	"context"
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
		"P1": {"lotId": "L1"},
		"P2": {"lotId": "L1"},
		"P3": {"lotId": "L2"},
		"P4": {"lotId": "L4"},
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

func TestProjectHistoryUnconfiguredZoom(t *testing.T) {
	cfg := historyInlineCfg()
	cfg.Stream.History.Zoom = []HistoryZoom{
		{Key: "truck", GroupBy: "$.truckId", Title: "'Camion ' & $id"},
	}
	_, err := ProjectHistory(cfg, historyDomainLockedOpenTruck(), HistoryQuery{Zoom: "lot", From: "2026-03-11", To: "2026-03-12"})
	if err == nil || err.Error() != `org: history zoom "lot" is not configured` {
		t.Fatalf("unconfigured lot zoom = %v", err)
	}
}

func TestProjectHistoryAbsentEmpty(t *testing.T) {
	cfg := historyInlineCfg()
	cfg.Stream.History = nil
	got, err := ProjectHistory(cfg, historyDomainLockedOpenTruck(), HistoryQuery{Zoom: "lot", From: "2026-03-11", To: "2026-03-12"})
	if err != nil || len(got.Cards) != 0 {
		t.Fatalf("absent history = %#v err=%v", got, err)
	}
}

func TestProjectHistoryClosedWhenFilters(t *testing.T) {
	cfg := historyInlineCfg()
	domain := historyDomainLockedOpenTruck()
	got, err := ProjectHistory(cfg, domain, HistoryQuery{Zoom: "lot", From: "2026-03-11", To: "2026-03-12"})
	if err != nil {
		t.Fatal(err)
	}
	keys := historyCardKeys(got)
	for _, k := range keys {
		if k == "L3" {
			t.Fatalf("unlocked L3 must be omitted, got %v", keys)
		}
	}
	if len(keys) != 3 || keys[0] != "L1" || keys[1] != "L2" || keys[2] != "L4" {
		t.Fatalf("lot cards = %v, want locked L1 L2 L4", keys)
	}
}

func TestProjectHistoryLockedWhileInstanceOpen(t *testing.T) {
	cfg := historyInlineCfg()
	domain := historyDomainLockedOpenTruck()
	// T1 has no Closing.At — still in Open Domain / Act now.
	got, err := ProjectHistory(cfg, domain, HistoryQuery{Zoom: "lot", From: "2026-03-11", To: "2026-03-12"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range got.Cards {
		if c.Key == "L1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("cards = %#v, want locked L1 while truck T1 is open", got.Cards)
	}
	open := openDomain(domain)
	if open.Entities["lot"]["L1"] == nil {
		t.Fatal("L1 should still be open in Domain (no Closing.At)")
	}
}

func TestProjectHistoryPlantDayFromCreatedAt(t *testing.T) {
	cfg := historyInlineCfg()
	domain := historyDomainLockedOpenTruck()
	got, err := ProjectHistory(cfg, domain, HistoryQuery{Zoom: "lot", From: "2026-03-11", To: "2026-03-12"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range got.Cards {
		if c.Key == "L1" || c.Key == "L2" {
			if c.Day != "2026-03-11" {
				t.Fatalf("card %s day = %q, want 2026-03-11 (Rome evening)", c.Key, c.Day)
			}
		}
	}
}

func TestProjectHistoryZoomsAndMeasures(t *testing.T) {
	cfg := historyInlineCfg()
	domain := historyDomainLockedOpenTruck()
	q := HistoryQuery{From: "2026-03-11", To: "2026-03-12"}

	lot, err := ProjectHistory(cfg, domain, HistoryQuery{Zoom: "lot", From: q.From, To: q.To})
	if err != nil {
		t.Fatal(err)
	}
	if lot.Drill != "" {
		t.Fatalf("lot drill = %q, want empty leaf", lot.Drill)
	}
	if len(lot.Cards) != 3 {
		t.Fatalf("lot cards = %d, want 3 (L1 L2 L4)", len(lot.Cards))
	}
	l1 := lot.Cards[0]
	if l1.Key != "L1" || measureValue(l1, "Netto") != 100 || measureValue(l1, "Bancali") != 2 {
		t.Fatalf("L1 measures = %#v", l1.Measures)
	}
	if measureValue(l1, "Recuperato") != 40 {
		t.Fatalf("L1 Recuperato = %v", measureValue(l1, "Recuperato"))
	}
	by := measureBy(l1, "Recuperato")
	if by["glass"] != 30 || by["alu"] != 10 {
		t.Fatalf("L1 breakdown = %#v", by)
	}
	if ratioValue(l1, "Resa") != 0.4 {
		t.Fatalf("L1 Resa = %v", ratioValue(l1, "Resa"))
	}

	truck, err := ProjectHistory(cfg, domain, HistoryQuery{Zoom: "truck", From: q.From, To: q.To})
	if err != nil {
		t.Fatal(err)
	}
	if truck.Drill != "lot" {
		t.Fatalf("truck drill = %q, want lot", truck.Drill)
	}
	if len(truck.Cards) != 2 || truck.Cards[0].Key != "T1" || truck.Cards[1].Key != "T2" {
		t.Fatalf("truck cards = %#v", historyCardKeys(truck))
	}
	if measureValue(truck.Cards[0], "Netto") != 150 {
		t.Fatalf("T1 Netto = %v, want sum 150", measureValue(truck.Cards[0], "Netto"))
	}
	t1By := measureBy(truck.Cards[0], "Recuperato")
	if t1By["glass"] != 35 || t1By["alu"] != 10 {
		t.Fatalf("T1 breakdown merge = %#v", t1By)
	}

	day, err := ProjectHistory(cfg, domain, HistoryQuery{Zoom: "day", From: q.From, To: q.To})
	if err != nil {
		t.Fatal(err)
	}
	if day.Drill != "truck" {
		t.Fatalf("day drill = %q, want truck", day.Drill)
	}
	if len(day.Cards) != 2 || day.Cards[0].Key != "2026-03-11" || day.Cards[1].Key != "2026-03-12" {
		t.Fatalf("day cards = %#v", historyCardKeys(day))
	}

	rng, err := ProjectHistory(cfg, domain, HistoryQuery{Zoom: "range", From: q.From, To: q.To})
	if err != nil {
		t.Fatal(err)
	}
	if rng.Drill != "day" {
		t.Fatalf("range drill = %q, want day", rng.Drill)
	}
	if len(rng.Cards) != 1 || rng.Cards[0].Key != "range" {
		t.Fatalf("range cards = %#v", rng.Cards)
	}
	if len(rng.Cards[0].DayBars) != 2 {
		t.Fatalf("day bars = %#v", rng.Cards[0].DayBars)
	}
	if measureValue(HistoryCard{Measures: rng.Cards[0].DayBars[0].Measures}, "Netto") != measureValue(day.Cards[0], "Netto") {
		t.Fatalf("range day bar Netto mismatch: bar=%v day=%v",
			measureValue(HistoryCard{Measures: rng.Cards[0].DayBars[0].Measures}, "Netto"),
			measureValue(day.Cards[0], "Netto"))
	}
}

func TestProjectHistoryRatioZeroWhenOverZero(t *testing.T) {
	cfg := historyInlineCfg()
	domain := EmptyDomain()
	putKind(&domain, "lot", EntityMap{"L0": {"locked": true, "truckId": "T1", "netWeight": 0.0}})
	domain.EntityMeta = map[string]map[string]EntityMeta{
		"lot": {"L0": {CreatedAt: time.Date(2026, 3, 11, 12, 0, 0, 0, mustLoc("Europe/Rome"))}},
	}
	got, err := ProjectHistory(cfg, domain, HistoryQuery{Zoom: "lot", From: "2026-03-11", To: "2026-03-11"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Cards) != 1 || ratioValue(got.Cards[0], "Resa") != 0 {
		t.Fatalf("ratio over zero = %#v", got.Cards)
	}
}

func TestProjectHistoryNonNumericMeasureIsZero(t *testing.T) {
	cfg := historyInlineCfg()
	cfg.Stream.History.Measures = []HistoryMeasure{{Label: "X", Expr: "$.notes"}}
	cfg.Stream.History.Ratios = nil
	domain := EmptyDomain()
	putKind(&domain, "lot", EntityMap{"L0": {"locked": true, "notes": "n/a"}})
	domain.EntityMeta = map[string]map[string]EntityMeta{
		"lot": {"L0": {CreatedAt: time.Date(2026, 3, 11, 12, 0, 0, 0, mustLoc("Europe/Rome"))}},
	}
	got, err := ProjectHistory(cfg, domain, HistoryQuery{Zoom: "lot", From: "2026-03-11", To: "2026-03-11"})
	if err != nil {
		t.Fatal(err)
	}
	if measureValue(got.Cards[0], "X") != 0 {
		t.Fatalf("non-numeric = %#v", got.Cards[0].Measures)
	}
}

func TestProjectHistoryLotLinks(t *testing.T) {
	cfg := historyInlineCfg()
	domain := historyDomainLockedOpenTruck()

	projected, err := ProjectHistory(cfg, domain, HistoryQuery{Zoom: "lot", From: "2026-03-11", To: "2026-03-11"})
	if err != nil {
		t.Fatal(err)
	}
	var l1 HistoryCard
	for _, c := range projected.Cards {
		if c.Key == "L1" {
			l1 = c
		}
	}
	if l1.EntityID != "L1" || l1.StreamInstanceID != "T1" || l1.DigitalLink != "" {
		t.Fatalf("projection lot link fields = %#v", l1)
	}

	truck, err := ProjectHistory(cfg, domain, HistoryQuery{Zoom: "truck", From: "2026-03-11", To: "2026-03-11"})
	if err != nil {
		t.Fatal(err)
	}
	if truck.Cards[0].DigitalLink != "" || truck.Cards[0].EntityID != "" {
		t.Fatalf("truck zoom must leave lot links empty: %#v", truck.Cards[0])
	}

	unchanged, err := EnrichHistoryDigitalLinks(context.Background(), projected, nil, Scope{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range unchanged.Cards {
		if c.Key == "L1" && c.DigitalLink != "" {
			t.Fatalf("nil dpps Enrich must leave DigitalLink empty: %#v", c)
		}
	}

	scope := Scope{Org: "synth", Stream: "pv-recovery"}
	dpps := NewMemoryDPPStore()
	if err := dpps.Create(context.Background(), DPPRecord{
		Org: scope.Org, Stream: scope.Stream, SubjectID: "L1",
		GTIN: "1", Lot: "L1", Serial: "1", DigitalLink: "https://example.test/dl/L1",
		IssuedAt: "2026-03-11T12:00:00Z", Snapshot: map[string]any{},
	}); err != nil {
		t.Fatal(err)
	}
	enriched, err := EnrichHistoryDigitalLinks(context.Background(), projected, dpps, scope)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range enriched.Cards {
		if c.Key != "L1" {
			continue
		}
		if c.DigitalLink != "https://example.test/dl/L1" || c.StreamInstanceID != "T1" {
			t.Fatalf("Enrich lot link = %#v", c)
		}
	}
	truckEnriched, err := EnrichHistoryDigitalLinks(context.Background(), truck, dpps, scope)
	if err != nil {
		t.Fatal(err)
	}
	if truckEnriched.Cards[0].DigitalLink != "" || truckEnriched.Cards[0].EntityID != "" {
		t.Fatalf("Enrich on non-leaf must leave links empty: %#v", truckEnriched.Cards[0])
	}
}

func TestReadHistoryDomainWindow(t *testing.T) {
	cfg := historyInlineCfg()
	store := NewMemoryDomainStore()
	scope := Scope{Org: "synth", Stream: "pv-recovery"}
	domain := historyDomainLockedOpenTruck()
	if err := store.Put(context.Background(), scope, domain); err != nil {
		t.Fatal(err)
	}
	got, err := ReadHistoryDomain(context.Background(), store, cfg, scope, "2026-03-11", "2026-03-11")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Entities["lot"]) != 3 {
		t.Fatalf("focus window = %#v, want L1 L2 L3", got.Entities["lot"])
	}
	if len(got.Entities["pallet"]) != 3 || got.Entities["pallet"]["P4"] != nil {
		t.Fatalf("related bound to focus = pallet %#v, want P1–P3 only", got.Entities["pallet"])
	}
	if len(got.Entities["container"]) != 3 || got.Entities["container"]["C4"] != nil {
		t.Fatalf("related bound to focus = container %#v, want C1–C3 only", got.Entities["container"])
	}
}

func TestReadHistoryDomainFollowsEveryRefToTheEntity(t *testing.T) {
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
	got, err := ReadHistoryDomain(context.Background(), store, cfg, scope, "2026-03-11", "2026-03-11")
	if err != nil {
		t.Fatal(err)
	}
	if got.Entities["container"]["C5"] == nil || len(got.Entities["container"]) != 4 {
		t.Fatalf("container reached only through secondarySourceLotId = %#v, want C1–C3 and C5", got.Entities["container"])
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

func TestPresentHistoryDefaultsAndLoad(t *testing.T) {
	cfg := historyInlineCfg()
	rome := mustLoc("Europe/Rome")
	now := time.Date(2026, 3, 12, 15, 0, 0, 0, rome)

	empty, err := PresentHistory(context.Background(), nil, cfg, Scope{}, HistoryQuery{}, now)
	if err != nil {
		t.Fatal(err)
	}
	if empty.Zoom != "range" || empty.From != "2026-03-06" || empty.To != "2026-03-12" || empty.Drill != "day" || len(empty.Cards) != 0 {
		t.Fatalf("nil store defaults = %#v", empty)
	}

	store := NewMemoryDomainStore()
	scope := Scope{Org: "synth", Stream: "pv-recovery"}
	if err := store.Put(context.Background(), scope, historyDomainLockedOpenTruck()); err != nil {
		t.Fatal(err)
	}
	got, err := PresentHistory(context.Background(), store, cfg, scope, HistoryQuery{
		Zoom: "not-a-zoom",
		From: "bogus",
		To:   "also-bogus",
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Zoom != "range" || got.From != "2026-03-06" || got.To != "2026-03-12" {
		t.Fatalf("resolved query = zoom %q from %q to %q", got.Zoom, got.From, got.To)
	}
	if len(got.Cards) == 0 {
		t.Fatal("expected projected cards for default window covering seed plant day")
	}
}

func historyCardKeys(h History) []string {
	out := make([]string, len(h.Cards))
	for i, c := range h.Cards {
		out[i] = c.Key
	}
	return out
}

func measureValue(c HistoryCard, label string) float64 {
	for _, m := range c.Measures {
		if m.Label == label {
			return m.Value
		}
	}
	return -1
}

func measureBy(c HistoryCard, label string) map[string]float64 {
	for _, m := range c.Measures {
		if m.Label == label {
			return m.By
		}
	}
	return nil
}

func ratioValue(c HistoryCard, label string) float64 {
	for _, r := range c.Ratios {
		if r.Label == label {
			return r.Value
		}
	}
	return -1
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

	board := ProjectActNow(cfg, open, OperatorIdentity{
		UserID: "logistic", Org: "feragame", Roles: []string{"logistic"},
	})
	if !actNowHas(board, "lot_processing", "weigh", SeedLoadDAID) {
		t.Fatalf("Act now must still list open work on truck A: %#v", board)
	}

	day := "2026-11-02"
	histDomain, err := ReadHistoryDomain(t.Context(), domains, cfg, FeragameScope(), day, day)
	if err != nil {
		t.Fatal(err)
	}
	hist, err := ProjectHistory(cfg, histDomain, HistoryQuery{Zoom: "lot", From: day, To: day})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range hist.Cards {
		if c.Key == SeedLoadCOID {
			found = true
			if c.StreamInstanceID != SeedTruckID {
				t.Fatalf("lot card stream instance = %q, want %s", c.StreamInstanceID, SeedTruckID)
			}
		}
	}
	if !found {
		t.Fatalf("History lot zoom missing locked %s: %#v", SeedLoadCOID, historyCardKeys(hist))
	}
}

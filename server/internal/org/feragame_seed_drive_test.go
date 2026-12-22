package org

import (
	"sort"
	"testing"
	"time"
)

func TestSeedDemoPlanStagesDomain(t *testing.T) {
	rome := mustLoc("Europe/Rome")
	to := time.Date(2026, 11, 20, 0, 0, 0, 0, rome) // Mon–Fri week

	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	passports := NewMemoryDPPStore()
	staging, err := PlannedSeedStaging(5, to, planTestRNG)
	if err != nil {
		t.Fatal(err)
	}
	_, err = SeedDemo(t.Context(), domains, configs, SeedOptions{
		WipeDomain: true,
		DPPs:       passports, Files: NewMemoryFileStore(),
		Staging: staging,
	})
	if err != nil {
		t.Fatal(err)
	}
	open, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	assertStagedPlanDomain(t, open)
	assertRecordedRoles(t, domains, configs, FeragameScope())

	// The zero SeedStaging is the default plan, never the matrix.
	defaultDomains := NewMemoryDomainStore()
	defaultConfigs := NewMemoryConfigStore()
	if _, err := SeedDemo(t.Context(), defaultDomains, defaultConfigs, SeedOptions{WipeDomain: true}); err != nil {
		t.Fatal(err)
	}
	def, err := defaultDomains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	assertStagedPlanDomain(t, def)
	// Matrix topology (locked CO + open DA + registered-only B lot) is not the plan path.
	if def.Kind("lot")[SeedLoadCOID]["locked"] == true &&
		def.Kind("lot")[SeedLoadDAID]["status"] == "open" &&
		def.Kind("lot")[SeedTruckBLotID] != nil &&
		def.Kind("lot")[SeedTruckBLotID]["status"] != "open" &&
		def.Kind("lot")[SeedTruckBLotID]["status"] != "fullyProcessed" {
		t.Fatal("zero SeedStaging staged the matrix topology")
	}
}

func TestSeedDriveBindsAndClocksEvents(t *testing.T) {
	c, domains, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	c.DPPs = NewMemoryDPPStore()
	scope := FeragameScope()

	rome := mustLoc("Europe/Rome")
	at := time.Date(2026, 11, 17, 10, 0, 0, 0, rome)
	events := []FeragameSeedEvent{
		{
			At: at,
			Op: OperatorIdentity{UserID: "seed-admin", Org: scope.Org, Roles: []string{"administration"}},
			Request: CommitRequest{
				TaskPath: "intake/truckArrive",
				Value:    map[string]any{"truckWeight": 16000.0},
				Mint:     startingNewMint(),
			},
			Bind: FeragameSeedBind{Truck: 1},
		},
		{
			At: at.Add(5 * time.Minute),
			Op: OperatorIdentity{UserID: "seed-admin", Org: scope.Org, Roles: []string{"administration"}},
			Request: CommitRequest{
				TaskPath: "intake/register",
				Value: map[string]any{
					"client":           "CO",
					"wasteCode":        "160214",
					"numeroFir":        "FIR-DRIVE-1",
					"palletCount":      2.0,
					"truckWeightAfter": 14600.0,
					"notes":            "",
				},
			},
			Bind: FeragameSeedBind{Truck: 1, Lot: 1},
		},
		{
			At:      at.Add(10 * time.Minute),
			Op:      OperatorIdentity{UserID: "seed-admin", Org: scope.Org, Roles: []string{"administration"}},
			Request: CommitRequest{TaskPath: "intake/weightCheck", Value: map[string]any{}},
			Bind:    FeragameSeedBind{Truck: 1},
		},
	}

	if err := driveFeragameSeed(t.Context(), c, scope, events); err != nil {
		t.Fatal(err)
	}

	open, err := domains.GetOpen(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	trucks := open.Kind("truck")
	if len(trucks) != 1 {
		t.Fatalf("open trucks = %#v, want 1", trucks)
	}
	var truckID string
	for id := range trucks {
		truckID = id
	}
	if truckID != "261117-1" {
		t.Fatalf("truck id = %q, want 261117-1 from event clock (not committer default)", truckID)
	}
	lots := open.Kind("lot")
	if len(lots) != 1 {
		t.Fatalf("open lots = %#v, want 1", lots)
	}
	var lotID string
	for id, facts := range lots {
		lotID = id
		if facts["truckId"] != truckID {
			t.Fatalf("lot truckId = %#v, want %q", facts["truckId"], truckID)
		}
	}
	if lotID != "CO-261117-1" {
		t.Fatalf("lot id = %q, want CO-261117-1", lotID)
	}
}

func TestSeedDriveWeekIntegration(t *testing.T) {
	rome := mustLoc("Europe/Rome")
	from := time.Date(2026, 11, 16, 0, 0, 0, 0, rome)
	to := time.Date(2026, 11, 22, 0, 0, 0, 0, rome)

	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	passports := NewMemoryDPPStore()
	staging, err := PlannedSeedStaging(7, to, planTestRNG)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := SeedDemo(t.Context(), domains, configs, SeedOptions{
		WipeDomain: true,
		DPPs:       passports, Files: NewMemoryFileStore(),
		Staging: staging,
	})
	if err != nil {
		t.Fatal(err)
	}
	scope := FeragameScope()

	open, err := domains.GetOpen(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	openLots := 0
	for id, facts := range open.Kind("lot") {
		if facts["status"] == "open" {
			openLots++
		}
		truckID, _ := facts["truckId"].(string)
		if _, ok := open.Kind("truck")[truckID]; !ok {
			t.Fatalf("Open Domain lot %s references closed truck %q", id, truckID)
		}
	}
	if openLots != 1 {
		t.Fatalf("open lots = %d, want exactly 1", openLots)
	}
	for id, facts := range open.Kind("pallet") {
		lotID, _ := facts["lotId"].(string)
		if _, ok := open.Kind("lot")[lotID]; !ok {
			t.Fatalf("Open Domain pallet %s lot %q not open", id, lotID)
		}
	}
	// Containers for still-open lots/trucks stay with them; incomplete ones may
	// outlive a closed truck via openWhile (carried floor bins).
	for id, facts := range open.Kind("container") {
		lotID, _ := facts["sourceLotId"].(string)
		if _, ok := open.Kind("lot")[lotID]; ok {
			continue
		}
		if facts["incomplete"] != true {
			t.Fatalf("Open Domain container %s lot %q not open and not incomplete", id, lotID)
		}
	}

	allLots, _, err := domains.ListEntitiesByKind(t.Context(), scope, "lot")
	if err != nil {
		t.Fatal(err)
	}
	locked := 0
	for _, facts := range allLots {
		if facts["locked"] == true {
			locked++
		}
	}
	passports.mu.RLock()
	passportCount := 0
	for _, rec := range passports.byKey {
		if rec.Org == scope.Org && rec.Stream == scope.Stream {
			passportCount++
		}
	}
	passports.mu.RUnlock()
	if passportCount != locked {
		t.Fatalf("passports = %d, locked lots = %d", passportCount, locked)
	}
	if locked == 0 {
		t.Fatal("expected locked lots with Passports over a week")
	}

	fromDay, toDay := from.Format(time.DateOnly), to.Format(time.DateOnly)
	totals, err := PresentHistory(t.Context(), domains, nil, cfg, scope, HistoryQuery{
		View: HistoryViewTotals, Range: HistoryRangeCustom, From: fromDay, To: toDay,
	}, to.Add(20*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if totals.Count != locked {
		t.Fatalf("History totals count = %d, want %d locked lots", totals.Count, locked)
	}
	rows, err := PresentHistory(t.Context(), domains, nil, cfg, scope, HistoryQuery{View: HistoryViewRows, Rows: HistoryRowsCap}, to.Add(20*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows.Rows) != locked {
		t.Fatalf("History rows = %d, want %d locked lots", len(rows.Rows), locked)
	}
	for _, row := range rows.Rows {
		if row.Day == "" {
			t.Fatalf("lot row missing plant day: %#v", row)
		}
		if len(row.Measures) == 0 {
			t.Fatalf("lot row %q missing measures: %#v", row.EntityID, row)
		}
	}

	containers, meta, err := domains.ListEntitiesByKind(t.Context(), scope, "container")
	if err != nil {
		t.Fatal(err)
	}
	assertBinChainsSumToLastReading(t, containers, meta)
}

func assertBinChainsSumToLastReading(t *testing.T, containers EntityMap, meta map[string]EntityMeta) {
	t.Helper()
	byMaterial := map[string][]string{}
	for id, facts := range containers {
		mat, _ := facts["material"].(string)
		byMaterial[mat] = append(byMaterial[mat], id)
	}
	for mat, ids := range byMaterial {
		sort.Slice(ids, func(i, j int) bool {
			a, b := meta[ids[i]].CreatedAt, meta[ids[j]].CreatedAt
			if !a.Equal(b) {
				return a.Before(b)
			}
			return ids[i] < ids[j]
		})
		var chain []string
		flush := func() {
			t.Helper()
			if len(chain) == 0 {
				return
			}
			var sum float64
			for _, id := range chain {
				w, _ := containers[id]["weight"].(float64)
				sum += w
			}
			last := containers[chain[len(chain)-1]]
			reading, _ := last["binWeight"].(float64)
			if sum != reading {
				t.Fatalf("%s chain %v: sum(weight)=%v, last binWeight=%v", mat, chain, sum, reading)
			}
			chain = nil
		}
		for _, id := range ids {
			_, continued := containers[id]["secondarySourceLotId"]
			if continued {
				if len(chain) == 0 {
					t.Fatalf("%s container %s continues with empty chain", mat, id)
				}
				chain = append(chain, id)
				continue
			}
			flush()
			chain = []string{id}
		}
		flush()
	}
}

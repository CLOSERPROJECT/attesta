package org

import "testing"

func TestSeedStagingString(t *testing.T) {
	if got := (SeedStaging{}).String(); got != "2026-10-31..2026-11-02" {
		t.Fatalf("zero String = %q", got)
	}
	if got, want := (SeedStaging{}).String(), DefaultSeedStaging(seedDemoClockDay).String(); got != want {
		t.Fatalf("zero String = %q, default = %q", got, want)
	}
	if got := MatrixSeedStaging().String(); got != "matrix" {
		t.Fatalf("matrix String = %q", got)
	}
}

func TestPlannedSeedStaging(t *testing.T) {
	for _, days := range []int{0, -1} {
		if _, err := PlannedSeedStaging(days, seedDemoClockDay, DefaultSeedRNG); err == nil {
			t.Fatalf("days %d: expected error", days)
		}
	}
	planned, err := PlannedSeedStaging(DefaultSeedDays, seedDemoClockDay, DefaultSeedRNG)
	if err != nil {
		t.Fatal(err)
	}
	if planned != DefaultSeedStaging(seedDemoClockDay) {
		t.Fatalf("planned %v != default %v", planned, DefaultSeedStaging(seedDemoClockDay))
	}
	if planned == MatrixSeedStaging() {
		t.Fatal("planned must differ from matrix")
	}
}

func TestSeedDemoZeroStagingLeavesOneOpenLotPerTruck(t *testing.T) {
	domains := NewMemoryDomainStore()
	if _, err := SeedDemo(t.Context(), domains, NewMemoryConfigStore(), SeedOptions{
		Target: SeedTargetFeragameDomain,
	}); err != nil {
		t.Fatal(err)
	}
	open, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if len(open.Kind("truck")) == 0 || len(open.Kind("lot")) == 0 {
		t.Fatalf("zero staging left no trucks/lots: trucks=%d lots=%d", len(open.Kind("truck")), len(open.Kind("lot")))
	}
	openPerTruck := map[string]int{}
	for id, facts := range open.Kind("lot") {
		if facts["status"] != "open" {
			continue
		}
		truck, _ := facts["truckId"].(string)
		if truck == "" {
			t.Fatalf("open lot %s has no truckId", id)
		}
		openPerTruck[truck]++
	}
	for truck, n := range openPerTruck {
		if n > 1 {
			t.Fatalf("truck %s holds %d open lots, want at most 1", truck, n)
		}
	}
}

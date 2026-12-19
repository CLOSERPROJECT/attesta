package org

import (
	"testing"
	"time"
)

func TestSeedStagingString(t *testing.T) {
	if got := (SeedStaging{}).String(); got != "2026-10-31..2026-11-02" {
		t.Fatalf("zero String = %q", got)
	}
	if got, want := (SeedStaging{}).String(), DefaultSeedStaging(seedDemoClockDay).String(); got != want {
		t.Fatalf("zero String = %q, default = %q", got, want)
	}
	if got := (SeedStaging{}).window().RNG; got != DefaultSeedRNG {
		t.Fatalf("zero RNG = %d, want %d", got, DefaultSeedRNG)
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

func TestSeedStagingEqualityIsTheResolvedPlantDayWindow(t *testing.T) {
	rome, err := loadPlantLocation(feragameSeedProfile.Timezone)
	if err != nil {
		t.Fatal(err)
	}
	morning := time.Date(2026, 12, 14, 8, 0, 0, 0, rome)
	evening := time.Date(2026, 12, 14, 21, 0, 0, 0, rome)
	planned, err := PlannedSeedStaging(DefaultSeedDays, morning, DefaultSeedRNG)
	if err != nil {
		t.Fatal(err)
	}
	for name, to := range map[string]time.Time{
		"later the same plant day": evening,
		"same instant in UTC":      morning.UTC(),
		"monotonic reading":        time.Now(),
	} {
		want := DefaultSeedStaging(to)
		got, err := PlannedSeedStaging(DefaultSeedDays, to, DefaultSeedRNG)
		if err != nil || got != want {
			t.Fatalf("%s: planned %v (%v) != default %v", name, got, err, want)
		}
	}
	if planned != DefaultSeedStaging(evening) {
		t.Fatalf("planned %v != default %v", planned, DefaultSeedStaging(evening))
	}
	if next := DefaultSeedStaging(evening.AddDate(0, 0, 1)); next == planned {
		t.Fatalf("different plant days compare equal: %v", next)
	}
}

func TestDefaultSeedStagingZeroToIsTheDemoClockDay(t *testing.T) {
	if got, want := DefaultSeedStaging(time.Time{}), DefaultSeedStaging(seedDemoClockDay); got != want {
		t.Fatalf("zero to = %v, want %v", got, want)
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

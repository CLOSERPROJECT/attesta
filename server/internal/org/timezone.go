package org

import (
	"fmt"
	"sync"
	"time"
	_ "time/tzdata" // runtime images ship no zoneinfo
)

var loadedLocations sync.Map // string → *time.Location

func loadPlantLocation(name string) (*time.Location, error) {
	if v, ok := loadedLocations.Load(name); ok {
		return v.(*time.Location), nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, err
	}
	actual, _ := loadedLocations.LoadOrStore(name, loc)
	return actual.(*time.Location), nil
}

// validateTimezone requires an IANA zone name. "Local" is rejected because it resolves to the
// server's zone, which would make the plant day depend on where the process runs.
func validateTimezone(cfg OrgConfig) error {
	if cfg.Timezone == "" {
		return fmt.Errorf("timezone is required (IANA name, e.g. Europe/Rome)")
	}
	if cfg.Timezone == "Local" {
		return fmt.Errorf("timezone %q is not an IANA zone name", cfg.Timezone)
	}
	if _, err := loadPlantLocation(cfg.Timezone); err != nil {
		return fmt.Errorf("timezone %q: %w", cfg.Timezone, err)
	}
	return nil
}

// PlantDay is the plant calendar day for t under cfg.Timezone (YYYY-MM-DD).
// It returns "" when the zone is unusable so `$today` stays unbound; falling back
// to UTC would put night work on the wrong day.
func PlantDay(cfg OrgConfig, t time.Time) string {
	return plantDay(cfg, t)
}

// plantDay is the one place that turns (now, Config) into the day `$today` binds. It returns ""
// when the zone is unusable so `$today` stays unbound; falling back to UTC would put night work
// on the wrong day.
func plantDay(cfg OrgConfig, t time.Time) string {
	if cfg.Timezone == "" || cfg.Timezone == "Local" {
		return ""
	}
	loc, err := loadPlantLocation(cfg.Timezone)
	if err != nil {
		return ""
	}
	return t.In(loc).Format(time.DateOnly)
}

// compactDay is the `$yymmdd` form of a plant day; "" when day is not YYYY-MM-DD.
func compactDay(day string) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return ""
	}
	return t.Format("060102")
}

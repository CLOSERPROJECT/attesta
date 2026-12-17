package org

import (
	"fmt"
	"strings"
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

func PlantDay(cfg OrgConfig, t time.Time) string {
	return plantDay(cfg, t)
}

// plantDay is the one place that turns (now, Config) into the day `$today` binds. It returns ""
// when the zone is unusable so `$today` stays unbound; falling back to UTC would put night work
// on the wrong day (ADR-0021).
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

func validPlantDay(day string) bool {
	_, err := time.Parse(time.DateOnly, strings.TrimSpace(day))
	return err == nil
}

func shiftPlantDay(day string, deltaDays int) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, deltaDays).Format(time.DateOnly)
}

// History range presets of the totals view. The plant day is the plant zone's, so "today"
// moves at plant midnight, never at UTC's.
const (
	HistoryRangeToday  = "today"
	HistoryRange7Days  = "7d"
	HistoryRangeMonth  = "month"
	HistoryRangeCustom = "custom"
)

// HistoryRanges lists the presets in the order the page offers them.
var HistoryRanges = []string{HistoryRangeToday, HistoryRange7Days, HistoryRangeMonth, HistoryRangeCustom}

// historyRange is the inclusive plant-day window of a preset. A custom range with an
// unusable window, or an unknown preset, is the last seven days. ok is false when the
// plant day is unbound: callers must not invent a UTC window (ADR-0021).
func historyRange(cfg OrgConfig, preset, from, to string, now time.Time) (start, end string, ok bool) {
	today := plantDay(cfg, now)
	if today == "" {
		return "", "", false
	}
	switch preset {
	case HistoryRangeToday:
		return today, today, true
	case HistoryRangeMonth:
		return today[:len(today)-2] + "01", today, true
	case HistoryRangeCustom:
		if validPlantDay(from) && validPlantDay(to) && from <= to {
			return from, to, true
		}
	}
	return shiftPlantDay(today, -6), today, true
}

// plantDayTimeRange maps an inclusive plant-day window to half-open UTC [start, end).
func plantDayTimeRange(cfg OrgConfig, from, to string) (time.Time, time.Time, error) {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if from == "" || to == "" {
		return time.Time{}, time.Time{}, fmt.Errorf("org: history from and to plant days are required")
	}
	if cfg.Timezone == "" || cfg.Timezone == "Local" {
		return time.Time{}, time.Time{}, fmt.Errorf("org: history requires a plant timezone")
	}
	loc, err := loadPlantLocation(cfg.Timezone)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("org: history timezone: %w", err)
	}
	start, err := time.ParseInLocation(time.DateOnly, from, loc)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("org: history from %q: %w", from, err)
	}
	endDay, err := time.ParseInLocation(time.DateOnly, to, loc)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("org: history to %q: %w", to, err)
	}
	if endDay.Before(start) {
		return time.Time{}, time.Time{}, fmt.Errorf("org: history to %q is before from %q", to, from)
	}
	end := endDay.AddDate(0, 0, 1)
	return start.UTC(), end.UTC(), nil
}

package org

import (
	"testing"
	"time"
)

func TestPlantDay(t *testing.T) {
	t.Parallel()
	rome := OrgConfig{Timezone: "Europe/Rome"}
	for _, tc := range []struct {
		name string
		cfg  OrgConfig
		at   time.Time
		want string
	}{
		{"crosses midnight in the plant zone", rome, time.Date(2026, 11, 2, 23, 30, 0, 0, time.UTC), "2026-11-03"},
		{"same day in the plant zone", rome, time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC), "2026-11-02"},
		{"summer offset", rome, time.Date(2026, 7, 1, 22, 30, 0, 0, time.UTC), "2026-07-02"},
		{"just before the summer switch", rome, time.Date(2026, 3, 28, 23, 30, 0, 0, time.UTC), "2026-03-29"},
		{"winter offset after the switch back", rome, time.Date(2026, 10, 25, 23, 30, 0, 0, time.UTC), "2026-10-26"},
		{"utc zone", OrgConfig{Timezone: "UTC"}, time.Date(2026, 11, 2, 23, 30, 0, 0, time.UTC), "2026-11-02"},
		{"empty zone leaves the day unbound", OrgConfig{}, time.Date(2026, 11, 2, 23, 30, 0, 0, time.UTC), ""},
		{"Local leaves the day unbound", OrgConfig{Timezone: "Local"}, time.Date(2026, 11, 2, 23, 30, 0, 0, time.UTC), ""},
		{"unknown zone leaves the day unbound", OrgConfig{Timezone: "Mars/Base"}, time.Date(2026, 11, 2, 23, 30, 0, 0, time.UTC), ""},
	} {
		if got := plantDay(tc.cfg, tc.at); got != tc.want {
			t.Errorf("%s: plantDay = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestPlantCalendarHelpers(t *testing.T) {
	t.Parallel()
	if !validPlantDay("2026-03-12") || validPlantDay("bogus") || validPlantDay("") {
		t.Fatal("validPlantDay")
	}
	if got := shiftPlantDay("2026-03-12", -6); got != "2026-03-06" {
		t.Fatalf("shiftPlantDay = %q", got)
	}
	if got := compactDay("2026-03-12"); got != "260312" {
		t.Fatalf("compactDay = %q", got)
	}
	if got := compactDay("nope"); got != "" {
		t.Fatalf("compactDay invalid = %q", got)
	}

	rome := OrgConfig{Timezone: "Europe/Rome"}
	start, end, err := plantDayTimeRange(rome, "2026-03-11", "2026-03-12")
	if err != nil {
		t.Fatal(err)
	}
	wantStart := time.Date(2026, 3, 11, 0, 0, 0, 0, mustLoc("Europe/Rome")).UTC()
	wantEnd := time.Date(2026, 3, 13, 0, 0, 0, 0, mustLoc("Europe/Rome")).UTC()
	if !start.Equal(wantStart) || !end.Equal(wantEnd) {
		t.Fatalf("plantDayTimeRange = %v %v, want %v %v", start, end, wantStart, wantEnd)
	}
	if _, _, err := plantDayTimeRange(OrgConfig{}, "2026-03-11", "2026-03-12"); err == nil {
		t.Fatal("plantDayTimeRange without timezone must fail")
	}
}

func TestValidateOrgConfigTimezone(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		tz      string
		wantErr bool
	}{
		{"iana name", "Europe/Rome", false},
		{"utc", "UTC", false},
		{"missing", "", true},
		{"Local", "Local", true},
		{"unknown", "Mars/Base", true},
	} {
		cfg := validStreamCfg()
		cfg.Timezone = tc.tz
		err := ValidateOrgConfig(cfg)
		if (err != nil) != tc.wantErr {
			t.Errorf("%s: ValidateOrgConfig err = %v, wantErr %v", tc.name, err, tc.wantErr)
		}
	}
}

func TestHistoryRangePresets(t *testing.T) {
	t.Parallel()
	rome := OrgConfig{Timezone: "Europe/Rome"}
	now := time.Date(2026, 3, 12, 15, 0, 0, 0, mustLoc("Europe/Rome"))
	cases := []struct {
		name             string
		preset, from, to string
		now              time.Time
		wantFrom, wantTo string
	}{
		{"7d", HistoryRange7Days, "", "", now, "2026-03-06", "2026-03-12"},
		{"month", HistoryRangeMonth, "", "", now, "2026-03-01", "2026-03-12"},
		{"today", HistoryRangeToday, "", "", now, "2026-03-12", "2026-03-12"},
		// Midnight in Rome is still the previous UTC day: the plant day moves at plant midnight.
		{"today at 00:30 Rome", HistoryRangeToday, "", "", time.Date(2026, 3, 11, 23, 30, 0, 0, time.UTC), "2026-03-12", "2026-03-12"},
		{"custom", HistoryRangeCustom, "2026-03-01", "2026-03-04", now, "2026-03-01", "2026-03-04"},
		{"inverted custom is 7d", HistoryRangeCustom, "2026-03-04", "2026-03-01", now, "2026-03-06", "2026-03-12"},
		{"custom without dates is 7d", HistoryRangeCustom, "", "", now, "2026-03-06", "2026-03-12"},
		{"unknown preset is 7d", "forever", "", "", now, "2026-03-06", "2026-03-12"},
	}
	for _, tc := range cases {
		from, to, ok := historyRange(rome, tc.preset, tc.from, tc.to, tc.now)
		if !ok || from != tc.wantFrom || to != tc.wantTo {
			t.Fatalf("%s = %q %q ok=%v, want %q %q", tc.name, from, to, ok, tc.wantFrom, tc.wantTo)
		}
	}
	if _, _, ok := historyRange(OrgConfig{}, HistoryRange7Days, "", "", now); ok {
		t.Fatal("unbound plant day must not invent a default window")
	}
}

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
	now := time.Date(2026, 3, 12, 15, 0, 0, 0, mustLoc("Europe/Rome"))
	from, to, ok := defaultHistoryPlantDays(rome, now)
	if !ok || from != "2026-03-06" || to != "2026-03-12" {
		t.Fatalf("defaultHistoryPlantDays = %q %q ok=%v", from, to, ok)
	}
	if _, _, ok := defaultHistoryPlantDays(OrgConfig{}, now); ok {
		t.Fatal("unbound plant day must not invent a default window")
	}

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

func TestResolveHistoryQueryNoSilentUTC(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 3, 12, 15, 0, 0, 0, time.UTC)
	q := resolveHistoryQuery(OrgConfig{}, HistoryQuery{}, now)
	if q.From != "" || q.To != "" {
		t.Fatalf("unbound plant day must not invent UTC window, got from=%q to=%q", q.From, q.To)
	}
	q = resolveHistoryQuery(OrgConfig{}, HistoryQuery{From: "bogus", To: "also"}, now)
	if q.From != "" || q.To != "" {
		t.Fatalf("invalid window without plant day must clear, got from=%q to=%q", q.From, q.To)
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

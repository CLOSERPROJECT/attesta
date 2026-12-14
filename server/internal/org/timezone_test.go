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

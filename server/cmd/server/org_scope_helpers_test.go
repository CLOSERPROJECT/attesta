package main

import "testing"

func TestOperatorOrgSlugPlatformAdminUsesQuery(t *testing.T) {
	got := operatorOrgSlug(true, "session-org", "feragame")
	if got != "feragame" {
		t.Fatalf("PA org = %q, want query org feragame", got)
	}
}

func TestOperatorOrgSlugPlatformAdminEmptyQuery(t *testing.T) {
	got := operatorOrgSlug(true, "session-org", "  ")
	if got != "" {
		t.Fatalf("PA empty query org = %q, want empty (not session)", got)
	}
}

func TestOperatorOrgSlugAffiliateKeepsSessionIgnoresQuery(t *testing.T) {
	got := operatorOrgSlug(false, "feragame", "other-org")
	if got != "feragame" {
		t.Fatalf("affiliate org = %q, want session feragame", got)
	}
}

func TestOrgEventsURLWithOrgScope(t *testing.T) {
	got := orgEventsURL("pv-recovery", "feragame")
	want := "/api/org/events?stream=pv-recovery&org=feragame"
	if got != want {
		t.Fatalf("orgEventsURL = %q, want %q", got, want)
	}
}

func TestOrgEventsURLWithoutOrgScope(t *testing.T) {
	got := orgEventsURL("pv-recovery", "")
	want := "/api/org/events?stream=pv-recovery"
	if got != want {
		t.Fatalf("orgEventsURL = %q, want %q", got, want)
	}
}

func TestOrgEventsURLEmptyStream(t *testing.T) {
	if got := orgEventsURL("", "feragame"); got != "" {
		t.Fatalf("empty stream orgEventsURL = %q, want empty", got)
	}
}

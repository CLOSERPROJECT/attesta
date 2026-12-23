package main

import (
	"testing"
)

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

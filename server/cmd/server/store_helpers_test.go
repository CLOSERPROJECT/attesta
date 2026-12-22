package main

import (
	"testing"
)

func TestCanonifyOptionalSlug(t *testing.T) {
	if got := canonifyOptionalSlug("   "); got != "" {
		t.Fatalf("canonifyOptionalSlug(blank) = %q, want empty", got)
	}
	if got := canonifyOptionalSlug("  ACME_Test Org  "); got != "acme-test-org" {
		t.Fatalf("canonifyOptionalSlug = %q, want acme-test-org", got)
	}

}

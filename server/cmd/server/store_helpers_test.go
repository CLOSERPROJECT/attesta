package main

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestCanonifyOptionalSlugAndHashLookupToken(t *testing.T) {
	if got := canonifyOptionalSlug("   "); got != "" {
		t.Fatalf("canonifyOptionalSlug(blank) = %q, want empty", got)
	}
	if got := canonifyOptionalSlug("  ACME_Test Org  "); got != "acme-test-org" {
		t.Fatalf("canonifyOptionalSlug = %q, want acme-test-org", got)
	}

	token := "  invite-secret  "
	sum := sha256.Sum256([]byte("invite-secret"))
	want := hex.EncodeToString(sum[:])
	if got := hashLookupToken(token); got != want {
		t.Fatalf("hashLookupToken = %q, want %q", got, want)
	}
}

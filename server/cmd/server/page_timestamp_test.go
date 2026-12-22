package main

import (
	"testing"
	"time"
)

func TestHumanReadableTraceabilityTime(t *testing.T) {
	if got := humanReadableTraceabilityTime(time.Time{}); got != "" {
		t.Fatalf("humanReadableTraceabilityTime(zero) = %q, want empty", got)
	}

	value := time.Date(2026, 3, 5, 14, 30, 0, 0, time.FixedZone("CET", 3600))
	if got := humanReadableTraceabilityTime(value); got != "2026-03-05 13:30 UTC" {
		t.Fatalf("humanReadableTraceabilityTime() = %q", got)
	}
}

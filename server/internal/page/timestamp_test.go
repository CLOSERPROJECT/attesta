package page_test

import (
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestHumanReadableTraceabilityTime(t *testing.T) {
	if got := page.Timestamp(time.Time{}); got != "" {
		t.Fatalf("humanReadableTraceabilityTime(zero) = %q, want empty", got)
	}

	value := time.Date(2026, 3, 5, 14, 30, 0, 0, time.FixedZone("CET", 3600))
	if got := page.Timestamp(value); got != "2026-03-05 13:30 UTC" {
		t.Fatalf("humanReadableTraceabilityTime() = %q", got)
	}
}

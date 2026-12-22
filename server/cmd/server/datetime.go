package main

import (
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

func humanReadableTraceabilityTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	// Language-neutral on purpose: this is the text before JavaScript rewrites a
	// <time> into the page locale, and the only text where no <time> wraps it.
	return value.UTC().Format("2006-01-02 15:04 MST")
}

func rfc3339UTC(value time.Time) string {
	return untp.FormatRFC3339UTC(value)
}

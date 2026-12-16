// Package publicorigin is the configured absolute origin for invite/reset/verify,
// mail AbsoluteURL, and Org $qrEndpoint (PUBLIC_BASE_URL). Empty means unset.
package publicorigin

import (
	"os"
	"strings"
)

// Normalize trims space and a trailing slash. Empty in → empty out.
func Normalize(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

// FromEnv reads PUBLIC_BASE_URL via Normalize.
func FromEnv() string {
	return Normalize(os.Getenv("PUBLIC_BASE_URL"))
}

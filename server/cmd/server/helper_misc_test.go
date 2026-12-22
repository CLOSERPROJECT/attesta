package main

import (
	"bytes"
	"errors"
	"log"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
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

func TestRFC3339UTC(t *testing.T) {
	if got := rfc3339UTC(time.Time{}); got != "" {
		t.Fatalf("rfc3339UTC(zero) = %q, want empty", got)
	}
	value := time.Date(2026, 3, 5, 14, 30, 0, 0, time.FixedZone("CET", 3600))
	if got := rfc3339UTC(value); got != "2026-03-05T13:30:00Z" {
		t.Fatalf("rfc3339UTC() = %q", got)
	}
}

func TestFlashMessageFromURLResolvesCatalog(t *testing.T) {
	server := &Server{catalogs: loadTestCatalogs(t)}
	if got := server.flashMessage(nil, server.flashCodeFromURL(nil, homeConfirmationQueryKey)); got != "" {
		t.Fatalf("flashMessage(nil) = %q, want empty", got)
	}

	req := httptest.NewRequest("GET", "/?"+homeConfirmationQueryKey+"=pa_error_invite_failed", nil)
	got := server.flashMessage(req, server.flashCodeFromURL(req, homeConfirmationQueryKey))
	want := loadTestCatalogs(t)[defaultLocale].T("pa_error_invite_failed")
	if got != want {
		t.Fatalf("flashMessage() = %q, want %q", got, want)
	}
}

func TestLogCapabilityCheckError(t *testing.T) {
	originalWriter := log.Writer()
	originalFlags := log.Flags()
	log.SetFlags(0)
	defer log.SetOutput(originalWriter)
	defer log.SetFlags(originalFlags)

	var output bytes.Buffer
	log.SetOutput(&output)

	logCapabilityCheckError(nil, "ignored")
	if output.Len() != 0 {
		t.Fatalf("expected no log output for nil error, got %q", output.String())
	}

	logCapabilityCheckError(errors.New("boom"), "capability %s", "check")
	if !strings.Contains(output.String(), "capability check: boom") {
		t.Fatalf("log output = %q, want capability check: boom", output.String())
	}
}

func TestNormalizeOptionalText(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"":          "",
		"  ":        "",
		"None":      "",
		"none":      "",
		" null ":    "",
		"nil":       "",
		"undefined": "",
		"Real copy": "Real copy",
		" None yet": "None yet",
	}
	for in, want := range cases {
		if got := normalizeOptionalText(in); got != want {
			t.Fatalf("normalizeOptionalText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveRolePalettePaletteOnlyFixtures(t *testing.T) {
	cases := []struct {
		name    string
		role    identity.Role
		palette string
	}{
		{
			name:    "palette only blue",
			role:    identity.Role{Slug: "chemist", Name: "Chemist", Palette: "blue"},
			palette: "blue",
		},
		{
			name:    "palette only emerald",
			role:    identity.Role{Slug: "chemist", Name: "Chemist", Palette: "emerald"},
			palette: "emerald",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := identity.ResolveRolePalette(tc.role); got != tc.palette {
				t.Fatalf("resolveRolePalette() = %q, want %q", got, tc.palette)
			}
		})
	}
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	logs := &bytes.Buffer{}
	previous := log.Writer()
	log.SetOutput(logs)
	t.Cleanup(func() { log.SetOutput(previous) })
	return logs
}

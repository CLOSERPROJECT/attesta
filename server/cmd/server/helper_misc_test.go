package main

import (
	"bytes"
	"errors"
	"log"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestFlashMessageFromURLResolvesCatalog(t *testing.T) {
	server := &Server{site: testSite(t)}
	if got := server.site.FlashText(nil, server.site.FlashCode(nil, "home_confirmation")); got != "" {
		t.Fatalf("FlashText(nil) = %q, want empty", got)
	}

	req := httptest.NewRequest("GET", "/?"+"home_confirmation"+"=pa_error_invite_failed", nil)
	got := server.site.FlashText(req, server.site.FlashCode(req, "home_confirmation"))
	want := loadTestCatalogs(t)[page.DefaultLocale].T("pa_error_invite_failed")
	if got != want {
		t.Fatalf("FlashText() = %q, want %q", got, want)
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

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	logs := &bytes.Buffer{}
	previous := log.Writer()
	log.SetOutput(logs)
	t.Cleanup(func() { log.SetOutput(previous) })
	return logs
}

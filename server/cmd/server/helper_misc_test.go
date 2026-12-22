package main

import (
	"bytes"
	"errors"
	"log"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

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
		if got := (Stage{Config: org.OrgConfig{Stream: &org.StreamConfig{Description: in}}}).description(); got != want {
			t.Fatalf("description of %q = %q, want %q", in, got, want)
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

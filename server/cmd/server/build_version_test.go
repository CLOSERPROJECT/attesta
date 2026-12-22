package main

import "testing"

func TestApplicationVersionUsesBuildCommit(t *testing.T) {
	original := buildCommit
	t.Cleanup(func() { buildCommit = original })
	buildCommit = "1234567890abcdef"

	if got, want := applicationVersion(), "1.1234567890ab"; got != want {
		t.Fatalf("applicationVersion() = %q, want %q", got, want)
	}
}

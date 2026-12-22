package main

import "testing"
import "github.com/CLOSERPROJECT/attesta/server/internal/page"

func TestApplicationVersionUsesBuildCommit(t *testing.T) {
	original := buildCommit
	t.Cleanup(func() { buildCommit = original })
	buildCommit = "1234567890abcdef"

	if got, want := applicationVersion(), "1.1234567890ab"; got != want {
		t.Fatalf("applicationVersion() = %q, want %q", got, want)
	}
}

func TestPageBaseIncludesBuildVersion(t *testing.T) {
	site := siteWith(page.Settings{BuildVersion: "1.abc1234"}, "")

	if got, want := site.Base(nil, "home_body").BuildVersion, "1.abc1234"; got != want {
		t.Fatalf("Base().BuildVersion = %q, want %q", got, want)
	}
}

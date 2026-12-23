package main

import (
	"strings"
	"testing"
)

// The commands must reach their own code, not start the server.
func TestRunHandsTheCommandsTheirArguments(t *testing.T) {
	if err := run(t.Context(), []string{" prepare ", "extra"}); err == nil || err.Error() != "prepare: unexpected arguments: extra" {
		t.Errorf("prepare: %v", err)
	}
	if err := run(t.Context(), []string{"seed", "--keep-domain"}); err == nil || !strings.HasPrefix(err.Error(), "seed: --keep-domain") {
		t.Errorf("seed: %v", err)
	}
	for _, args := range [][]string{nil, {"serve"}} {
		if got := command(args); got == "seed" || got == "prepare" {
			t.Errorf("command(%v) = %q", args, got)
		}
	}
}

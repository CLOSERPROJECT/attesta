package demo

import (
	"strings"
	"testing"
)

func TestSeedReadsItsFlagsBeforeItTouchesAnything(t *testing.T) {
	t.Setenv("MONGODB_URI", "mongodb://127.0.0.1:1/?connectTimeoutMS=1&serverSelectionTimeoutMS=1")
	for _, tc := range []struct{ args, want string }{
		{"--help", ""},
		{"--feragame-config --feragame-full", "mutually exclusive"},
		{"--keep-domain", "--keep-domain is only valid"},
		{"--days 3", "--days/--to/--rng require"},
		{"--feragame-config", "mongo ping"},
	} {
		err := Seed(t.Context(), strings.Fields(tc.args))
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("Seed(%s) = %v, want %q", tc.args, err, tc.want)
		}
	}
}

func TestPrepareDoesNothingUnlessSeedingIsOn(t *testing.T) {
	t.Setenv("ATTESTA_SEED", "")
	if err := Prepare(t.Context(), nil); err != nil {
		t.Errorf("disabled: %v", err)
	}
	for _, tc := range []struct{ args, want string }{
		{"--help", "usage: attesta prepare"},
		{"extra", "unexpected arguments: extra"},
		{"--policy=nope", "unknown policy"},
	} {
		if err := Prepare(t.Context(), strings.Fields(tc.args)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Prepare(%s) = %v, want %q", tc.args, err, tc.want)
		}
	}
}

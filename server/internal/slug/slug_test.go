package slug

import (
	"slices"
	"testing"
)

func TestFrom(t *testing.T) {
	for name, want := range map[string]string{
		"  Photovoltaic Panels ": "photovoltaic-panels",
		"snake_case__name":       "snake-case-name",
		"--A/B & C--":            "a-b-c",
		"Qualità 2":              "qualit-2",
		"   ":                    "item",
		"漢字":                     "item",
	} {
		if got := From(name); got != want {
			t.Errorf("From(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestUnique(t *testing.T) {
	got := Unique([]string{"Line Lead", "viewer", "line-lead", " Viewer "})
	if want := []string{"line-lead", "viewer"}; !slices.Equal(got, want) {
		t.Errorf("Unique = %q, want %q", got, want)
	}
	if got := Unique(nil); got == nil || len(got) != 0 {
		t.Errorf("Unique(nil) = %#v, want an empty list", got)
	}
}

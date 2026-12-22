package slug

import "testing"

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

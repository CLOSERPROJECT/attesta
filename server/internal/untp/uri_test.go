package untp

import "testing"

func TestIsURI(t *testing.T) {
	for text, want := range map[string]bool{
		"https://example.org/plants/1?a=b&c=(d)#e":  true,
		"HTTPS://example.org":                       true,
		"http://localhost:3000/01/095/10/%2F%C3%A8": true,
		"https://[2001:db8::1]:8443/a":              true,
		"urn:example:plant:1":                       true,
		"did:web:attesta.example%3A3000":            true,

		"":                            false,
		"plants":                      false,
		"/plants/1":                   false,
		"//example.org/plants/1":      false,
		"urn:":                        false,
		"1https://example.org":        false,
		"https://example.org/plant 1": false,
		" https://example.org":        false,
		"https://example.org/a\n":     false,
		"https://example.org/caffè":   false,
		"https://caffè.example":       false,
		"https://example.org/{id}":    false,
		"https://example.org/<id>":    false,
		`https://example.org/"id"`:    false,
		"https://example.org/a|b":     false,
		`https://example.org/a\b`:     false,
		"https://example.org/a^b`":    false,
		"https://example.org/100%":    false,
		"https://example.org/%zz":     false,
		"https://example.org/a[1]":    false,
		"https://example.org/a#b#c":   false,
		"https:example.org":           false,
		"https:///plants/1":           false,
		"http://:3000/plants":         false,
	} {
		if got := IsURI(text); got != want {
			t.Errorf("IsURI(%q) = %v", text, got)
		}
	}
}

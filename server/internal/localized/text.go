// Package localized holds text that people edit in several languages, as opposed
// to interface copy, which lives in the message catalogs.
package localized

import (
	"maps"
	"slices"
	"strings"
)

// Primary is the locale authors must fill in; every other one falls back to it.
const Primary = "en"

// Text maps a locale code to its text.
type Text map[string]string

// In falls back to Primary, then to any text there is.
func (t Text) In(locale string) string {
	for _, l := range append([]string{locale, Primary}, slices.Sorted(maps.Keys(t))...) {
		if t[l] != "" {
			return t[l]
		}
	}
	return ""
}

// With puts the texts of given over those of t, blank ones too.
func (t Text) With(given Text) Text {
	out := Text{}
	maps.Copy(out, t)
	maps.Copy(out, given)
	return out
}

// Clean trims every text and drops blank ones, so that In falls back past them.
func (t Text) Clean() Text {
	out := Text{}
	for locale, text := range t {
		if text = strings.TrimSpace(text); text != "" {
			out[locale] = text
		}
	}
	return out
}

// Package slug turns names that people type into parts of an address.
package slug

import (
	"regexp"
	"slices"
	"strings"
)

var other = regexp.MustCompile(`[^a-z0-9]+`)

// From keeps ASCII letters and digits only. A name without any gives "item".
func From(name string) string {
	slug := strings.Trim(other.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if slug == "" {
		return "item"
	}
	return slug
}

// Unique gives the slug of every name, in the order of the names and each only once.
func Unique(names []string) []string {
	slugs := make([]string, 0, len(names))
	for _, name := range names {
		if slug := From(name); !slices.Contains(slugs, slug) {
			slugs = append(slugs, slug)
		}
	}
	return slugs
}

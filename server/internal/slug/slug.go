// Package slug turns names that people type into parts of an address.
package slug

import (
	"regexp"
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

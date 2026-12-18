// Package palette names the hues authored Config and Identity roles may use.
// The names mirror web/src/styles/role-palette.css (server templates) and app/src/lib/org/palette/palette.css (Org SPA).
package palette

import "slices"

// Keys are the authorable hues; Fallback is not one of them.
var Keys = []string{
	"red", "orange", "amber", "yellow", "lime", "green", "emerald", "teal", "cyan",
	"sky", "blue", "indigo", "violet", "purple", "fuchsia", "pink", "rose",
}

// Fallback styles an unresolved role. It is in the CSS but never hashed into or authored.
const Fallback = "fallback"

func Valid(name string) bool {
	return slices.Contains(Keys, name)
}

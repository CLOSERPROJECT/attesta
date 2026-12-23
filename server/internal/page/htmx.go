package page

import (
	"net/http"
	"strings"
)

// IsHTMX says that the browser asks for a part of a page, to swap it into the one it shows.
func IsHTMX(r *http.Request) bool {
	return r != nil && strings.EqualFold(r.Header.Get("HX-Request"), "true")
}

// Swaps says that the part goes into the element with this id.
func Swaps(r *http.Request, id string) bool {
	return IsHTMX(r) && swapTarget(r) == id
}

// SwapsConsole says that the part is a whole Console.
func SwapsConsole(r *http.Request) bool {
	return IsHTMX(r) && (swapTarget(r) == "" || swapTarget(r) == "admin-console")
}

func swapTarget(r *http.Request) string {
	return strings.TrimSpace(r.Header.Get("HX-Target"))
}

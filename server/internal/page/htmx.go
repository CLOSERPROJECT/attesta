package page

import (
	"net/http"
	"strings"
)

func HTMXTarget(r *http.Request) string {
	if r == nil {
		return ""
	}
	return strings.TrimSpace(r.Header.Get("HX-Target"))
}

func WantsConsole(r *http.Request) bool {
	if !IsHTMX(r) {
		return false
	}
	target := HTMXTarget(r)
	return target == "" || target == "admin-console"
}

func IsHTMX(r *http.Request) bool {
	if r == nil {
		return false
	}
	return strings.EqualFold(r.Header.Get("HX-Request"), "true")
}

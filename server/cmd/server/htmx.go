package main

import (
	"net/http"
	"strings"
)

func htmxTargetID(r *http.Request) string {
	if r == nil {
		return ""
	}
	return strings.TrimSpace(r.Header.Get("HX-Target"))
}

func wantsAdminConsolePartial(r *http.Request) bool {
	if !isHTMXRequest(r) {
		return false
	}
	target := htmxTargetID(r)
	return target == "" || target == "admin-console"
}

func isHTMXRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	return strings.EqualFold(r.Header.Get("HX-Request"), "true")
}

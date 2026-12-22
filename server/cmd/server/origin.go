package main

import (
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/publicorigin"
)

func shouldSecureCookie(r *http.Request) bool {
	if boolEnvOr("COOKIE_SECURE", false) {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		return true
	}
	return r.TLS != nil
}

func requestBaseURL(r *http.Request) string {
	scheme := "http"
	if shouldSecureCookie(r) {
		scheme = "https"
	}
	host := strings.TrimSpace(r.Host)
	if host == "" {
		host = "localhost:3000"
	}
	return scheme + "://" + host
}

func redirectBaseURL(r *http.Request) string {
	if base := publicorigin.FromEnv(); base != "" {
		return base
	}
	return requestBaseURL(r)
}

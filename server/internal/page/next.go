package page

import (
	"net/http"
	"net/url"
	"strings"
	"unicode"
)

// Browsers read "\" as "/" and strip tabs and newlines from URLs, so "/\evil"
// and "/\t/evil" would leave the site as "//evil" if only "//" were refused.
func safeRelativePath(raw, fallback string) string {
	path := strings.TrimSpace(raw)
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return fallback
	}
	if strings.ContainsFunc(path, func(r rune) bool { return r == '\\' || unicode.IsControl(r) }) {
		return fallback
	}
	if u, err := url.Parse(path); err != nil || u.Scheme != "" || u.Host != "" {
		return fallback
	}
	return path
}

// The locale link must lead to a page the browser can GET again. After a failed
// POST the request URI is the form action, and inside an HTMX swap it is the
// fragment endpoint, so those take the page the browser is showing instead.
func localeNext(r *http.Request) string {
	if r == nil || r.URL == nil {
		return "/"
	}
	if r.Header.Get("HX-Request") == "true" {
		return samePagePathFromHeader(r, "HX-Current-URL")
	}
	if r.Method != "" && r.Method != http.MethodGet && r.Method != http.MethodHead {
		return samePagePathFromHeader(r, "Referer")
	}
	return safeRelativePath(r.URL.RequestURI(), "/")
}

func samePagePathFromHeader(r *http.Request, header string) string {
	u, err := url.Parse(strings.TrimSpace(r.Header.Get(header)))
	if err != nil || u.Host == "" || u.Host != r.Host {
		return "/"
	}
	return safeRelativePath(u.RequestURI(), "/")
}

func NextPath(r *http.Request, fallback string) string {
	next := strings.TrimSpace(r.URL.Query().Get("next"))
	if r.Method == http.MethodPost {
		_ = r.ParseForm()
		if formNext := strings.TrimSpace(r.FormValue("next")); formNext != "" {
			next = formNext
		}
	}
	return safeRelativePath(next, fallback)
}

// HomeOr is where a decision about a request leads: back to the home when it was taken
// there, else to fallback. No other "next" is followed.
func HomeOr(r *http.Request, fallback string) string {
	switch strings.TrimSpace(r.FormValue("next")) {
	case HomePath, HomePath + "/":
		return HomePath
	}
	return fallback
}

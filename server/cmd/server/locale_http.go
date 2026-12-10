package main

import (
	"net/http"
	"net/url"
	"strings"
	"unicode"
)

const localeCookieMaxAge = 34560000 // seconds; matches Paraglide /app runtime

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
func localeNextFromRequest(r *http.Request) string {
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

func supportedLocale(lang string) (string, bool) {
	lang = strings.TrimSpace(lang)
	for _, locale := range supportedLocales {
		if lang == locale {
			return locale, true
		}
	}
	return "", false
}

func writeLocaleCookie(w http.ResponseWriter, r *http.Request, lang string) {
	http.SetCookie(w, &http.Cookie{
		Name:     localeCookie,
		Value:    lang,
		Path:     "/",
		MaxAge:   localeCookieMaxAge,
		SameSite: http.SameSiteLaxMode,
		Secure:   shouldSecureCookie(r),
	})
}

func (s *Server) handleLocale(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	next := safeNextPath(r, "/")
	if lang, ok := supportedLocale(r.URL.Query().Get("lang")); ok {
		writeLocaleCookie(w, r, lang)
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

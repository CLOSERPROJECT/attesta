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

func localeNextFromRequest(r *http.Request) string {
	if r == nil || r.URL == nil {
		return "/"
	}
	return safeRelativePath(r.URL.RequestURI(), "/")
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
	lang, ok := supportedLocale(r.URL.Query().Get("lang"))
	if !ok {
		http.Redirect(w, r, next, http.StatusSeeOther)
		return
	}
	writeLocaleCookie(w, r, lang)
	http.Redirect(w, r, next, http.StatusSeeOther)
}

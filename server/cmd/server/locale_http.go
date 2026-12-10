package main

import (
	"net/http"
	"strings"
)

const localeCookieMaxAge = 34560000 // seconds; matches Paraglide /app runtime

func safeRelativePath(raw, fallback string) string {
	path := strings.TrimSpace(raw)
	if path == "" || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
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
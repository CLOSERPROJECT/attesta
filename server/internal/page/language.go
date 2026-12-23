package page

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
)

const (
	defaultLanguage      = "en"
	languageCookie       = "PARAGLIDE_LOCALE"
	languageCookieMaxAge = 34560000 // seconds; matches Paraglide /app runtime
)

var Languages = []string{"it", "en"}

// KnownLanguage is empty when the site does not speak lang.
func KnownLanguage(lang string) (string, bool) {
	lang = strings.TrimSpace(lang)
	for _, locale := range Languages {
		if lang == locale {
			return locale, true
		}
	}
	return "", false
}

// languageOption is one entry of a language menu. LabelKey is the message with its name.
type languageOption struct {
	Code     string
	LabelKey string
	Icon     string
	Current  bool
}

func languageOptions(current string) []languageOption {
	var options []languageOption
	for _, code := range Languages {
		options = append(options, languageOption{
			Code: code, LabelKey: "chrome_locale_" + code, Icon: languageIcon(code), Current: code == current,
		})
	}
	return options
}

func languageIcon(code string) string {
	return "icon-flag-" + code
}

// Names are Paraglide's strategy entries so the sync test can compare this
// order with /app's configuration.
var languageSources = []string{"cookie", "preferredLanguage", "baseLocale"}

func Language(r *http.Request) string {
	if r == nil {
		return defaultLanguage
	}
	for _, source := range languageSources {
		switch source {
		case "cookie":
			if c, err := r.Cookie(languageCookie); err == nil {
				if locale, ok := KnownLanguage(c.Value); ok {
					return locale
				}
			}
		case "preferredLanguage":
			if locale, ok := languageOfBrowser(r.Header.Get("Accept-Language")); ok {
				return locale
			}
		case "baseLocale":
			return defaultLanguage
		}
	}
	return defaultLanguage
}

// Mirrors Paraglide's preferredLanguage strategy in /app so both surfaces pick
// the same locale: the most preferred supported tag wins, trying the full tag
// before its base language ("it-CH" matches "it").
func languageOfBrowser(header string) (string, bool) {
	type preference struct {
		tag string
		q   float64
	}
	var prefs []preference
	for _, part := range strings.Split(header, ",") {
		fields := strings.Split(strings.TrimSpace(part), ";")
		tag := strings.ToLower(strings.TrimSpace(fields[0]))
		if tag == "" || tag == "*" {
			continue
		}
		q := 1.0
		for _, param := range fields[1:] {
			if v, ok := strings.CutPrefix(strings.TrimSpace(param), "q="); ok {
				if parsed, err := strconv.ParseFloat(v, 64); err == nil {
					q = parsed
				}
			}
		}
		if q > 0 {
			prefs = append(prefs, preference{tag, q})
		}
	}
	sort.SliceStable(prefs, func(i, j int) bool { return prefs[i].q > prefs[j].q })
	for _, p := range prefs {
		if locale, ok := KnownLanguage(p.tag); ok {
			return locale, true
		}
		base, _, _ := strings.Cut(p.tag, "-")
		if locale, ok := KnownLanguage(base); ok {
			return locale, true
		}
	}
	return "", false
}

func hasLanguageCookie(r *http.Request) bool {
	c, err := r.Cookie(languageCookie)
	if err != nil {
		return false
	}
	_, ok := KnownLanguage(c.Value)
	return ok
}

func writeLanguageCookie(w http.ResponseWriter, r *http.Request, lang string) {
	http.SetCookie(w, &http.Cookie{
		Name:     languageCookie,
		Value:    lang,
		Path:     "/",
		MaxAge:   languageCookieMaxAge,
		SameSite: http.SameSiteLaxMode,
		Secure:   SecureCookie(r),
	})
}

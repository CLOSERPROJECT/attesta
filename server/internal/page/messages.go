package page

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultLocale = "en"
	LocaleCookie  = "PARAGLIDE_LOCALE"
	// Same inlang envelope as app/messages; not a message.
	catalogSchemaKey = "$schema"
)

var Languages = []string{"it", "en"}

func KnownLanguage(lang string) (string, bool) {
	lang = strings.TrimSpace(lang)
	for _, locale := range Languages {
		if lang == locale {
			return locale, true
		}
	}
	return "", false
}

func ChromeLocaleLabelKey(code string) string {
	return "chrome_locale_" + code
}

func chromeLocaleIcon(code string) string {
	return "icon-flag-" + code
}

type LanguageOption struct {
	Code     string
	LabelKey string
	Icon     string
	Current  bool
}

func LanguageOptions(current string) []LanguageOption {
	out := make([]LanguageOption, 0, len(Languages))
	for _, code := range Languages {
		out = append(out, LanguageOption{
			Code:     code,
			LabelKey: ChromeLocaleLabelKey(code),
			Icon:     chromeLocaleIcon(code),
			Current:  code == current,
		})
	}
	return out
}

type Catalog map[string]string
type Catalogs map[string]Catalog

// T returns the message for key with {name} placeholders replaced by the
// name/value pairs in args. A missing key returns the key so gaps are visible
// on the page instead of blank.
func (c Catalog) T(key string, args ...any) string {
	msg, ok := c[key]
	if !ok {
		return key
	}
	for i := 0; i+1 < len(args); i += 2 {
		msg = strings.ReplaceAll(msg, "{"+fmt.Sprint(args[i])+"}", fmt.Sprint(args[i+1]))
	}
	return msg
}

// Message is one piece of user-facing copy: a catalog key with named args, or
// literal Text for content we do not own (user input, taxonomy names, errors).
type Message struct {
	Key  string
	Args []any
	Text string
}

func Say(key string, args ...any) Message {
	return Message{Key: key, Args: args}
}

func Literal(text string) Message {
	return Message{Text: text}
}

func (m Message) IsZero() bool {
	return m.Key == "" && strings.TrimSpace(m.Text) == ""
}

func (c Catalog) Message(m Message) string {
	if m.Key != "" {
		return c.T(m.Key, m.Args...)
	}
	return m.Text
}

// ShortDay prints a plant day as "16 Dec" / "16 dic". The year is left out: rows are
// recent, and the caller keeps the ISO day in a title. Input that is not YYYY-MM-DD is
// returned unchanged.
func (c Catalog) ShortDay(day string) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return c.T("date_day_short", "day", t.Day(), "month", c.T(fmt.Sprintf("date_month_short_%d", int(t.Month()))))
}

func (c Catalog) Has(key string) bool {
	_, ok := c[key]
	return ok
}

func loadCatalogs(files fs.FS, dir string) (Catalogs, error) {
	cats := make(Catalogs, len(Languages))
	for _, locale := range Languages {
		name := path.Join(dir, locale+".json")
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, fmt.Errorf("read catalog %s: %w", name, err)
		}
		var entries map[string]string
		if err := json.Unmarshal(raw, &entries); err != nil {
			return nil, fmt.Errorf("parse catalog %s: %w", name, err)
		}
		delete(entries, catalogSchemaKey)
		cats[locale] = Catalog(entries)
	}
	return cats, nil
}

// Names are Paraglide's strategy entries so the sync test can compare this
// order with /app's configuration.
var localeResolutionOrder = []string{"cookie", "preferredLanguage", "baseLocale"}

func Language(r *http.Request) string {
	if r == nil {
		return DefaultLocale
	}
	for _, source := range localeResolutionOrder {
		switch source {
		case "cookie":
			if c, err := r.Cookie(LocaleCookie); err == nil {
				if locale, ok := KnownLanguage(c.Value); ok {
					return locale
				}
			}
		case "preferredLanguage":
			if locale, ok := localeFromAcceptLanguage(r.Header.Get("Accept-Language")); ok {
				return locale
			}
		case "baseLocale":
			return DefaultLocale
		}
	}
	return DefaultLocale
}

// Mirrors Paraglide's preferredLanguage strategy in /app so both surfaces pick
// the same locale: the most preferred supported tag wins, trying the full tag
// before its base language ("it-CH" matches "it").
func localeFromAcceptLanguage(header string) (string, bool) {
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

// bindLocale gives tmpl the functions that depend on the language.
func bindLocale(tmpl *template.Template, cat Catalog, locale string) {
	tmpl.Funcs(template.FuncMap{
		"t":        cat.T,
		"tm":       cat.Message,
		"shortDay": cat.ShortDay,
		"lang":     func() string { return locale },
		"locales": func() []LanguageOption {
			return LanguageOptions(locale)
		},
		"localeIcon": func() string {
			return chromeLocaleIcon(locale)
		},
		"render": func(name string, data any) (template.HTML, error) {
			return renderTemplate(tmpl, name, data)
		},
	})
}

func hasLocaleCookie(r *http.Request) bool {
	c, err := r.Cookie(LocaleCookie)
	if err != nil {
		return false
	}
	_, ok := KnownLanguage(c.Value)
	return ok
}

package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

const (
	defaultLocale = "en"
	localeCookie  = "PARAGLIDE_LOCALE"
	// Dir is relative to cwd, like templateGlobPatterns.
	messagesDir = "messages"
	// Same inlang envelope as app/messages; not a message.
	catalogSchemaKey = "$schema"
)

var supportedLocales = []string{"it", "en"}

func supportedLocale(lang string) (string, bool) {
	lang = strings.TrimSpace(lang)
	for _, locale := range supportedLocales {
		if lang == locale {
			return locale, true
		}
	}
	return "", false
}

func chromeLocaleLabelKey(code string) string {
	return "chrome_locale_" + code
}

func chromeLocaleIcon(code string) string {
	return "icon-flag-" + code
}

type TemplateLocale struct {
	Code     string
	LabelKey string
	Icon     string
	Current  bool
}

func chromeLocales(current string) []TemplateLocale {
	out := make([]TemplateLocale, 0, len(supportedLocales))
	for _, code := range supportedLocales {
		out = append(out, TemplateLocale{
			Code:     code,
			LabelKey: chromeLocaleLabelKey(code),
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

func catalogMessage(key string, args ...any) Message {
	return Message{Key: key, Args: args}
}

func literalMessage(text string) Message {
	return Message{Text: text}
}

func endedEarlyChrome(status, reason string) (reasonKey string, detail Message) {
	switch status {
	case processStatusTerminated:
		detail = literalMessage(reason)
		if detail.Text == "" {
			detail = catalogMessage("stream_chrome_no_reason")
		}
		return "stream_chrome_ended_early_title", detail
	case "skipped":
		return "stream_chrome_ended_early_title", catalogMessage("stream_substep_skipped_detail")
	default:
		return "", Message{}
	}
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

func (c Catalog) StreamTimelineStatus(status string) string {
	s := strings.TrimSpace(status)
	switch s {
	case "available", "active", "locked", "done", "terminated":
		return c.T("stream_status_" + s)
	default:
		return s
	}
}

// TaskStatus labels an Org Task status (ADR-0018). Kept apart from
// StreamTimelineStatus (Formata substeps) because both say "active" for
// different states.
func (c Catalog) TaskStatus(status string) string {
	s := strings.TrimSpace(status)
	switch org.TaskStatus(s) {
	case org.TaskStatusTodo, org.TaskStatusActive, org.TaskStatusUpcoming, org.TaskStatusIdle, org.TaskStatusDone:
		return c.T("stream_status_" + s)
	default:
		return s
	}
}

func (c Catalog) StreamFilterStatus(status string) string {
	s := strings.TrimSpace(status)
	switch s {
	case "all", "available", "active", "done", "terminated":
		return c.T("stream_filter_status_" + s)
	default:
		return c.StreamTimelineStatus(status)
	}
}

func loadCatalogs(dir string) (Catalogs, error) {
	cats := make(Catalogs, len(supportedLocales))
	for _, locale := range supportedLocales {
		path := filepath.Join(dir, locale+".json")
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read catalog %s: %w", path, err)
		}
		var entries map[string]string
		if err := json.Unmarshal(raw, &entries); err != nil {
			return nil, fmt.Errorf("parse catalog %s: %w", path, err)
		}
		delete(entries, catalogSchemaKey)
		cats[locale] = Catalog(entries)
	}
	return cats, nil
}

// Names are Paraglide's strategy entries so the sync test can compare this
// order with /app's configuration.
var localeResolutionOrder = []string{"cookie", "preferredLanguage", "baseLocale"}

func localeFromRequest(r *http.Request) string {
	if r == nil {
		return defaultLocale
	}
	for _, source := range localeResolutionOrder {
		switch source {
		case "cookie":
			if c, err := r.Cookie(localeCookie); err == nil {
				if locale, ok := supportedLocale(c.Value); ok {
					return locale
				}
			}
		case "preferredLanguage":
			if locale, ok := localeFromAcceptLanguage(r.Header.Get("Accept-Language")); ok {
				return locale
			}
		case "baseLocale":
			return defaultLocale
		}
	}
	return defaultLocale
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
		if locale, ok := supportedLocale(p.tag); ok {
			return locale, true
		}
		base, _, _ := strings.Cut(p.tag, "-")
		if locale, ok := supportedLocale(base); ok {
			return locale, true
		}
	}
	return "", false
}

// bindLocale registers the locale-bound funcs on tmpl. render must close over
// tmpl itself: a clone executing partials through the base set would use the
// wrong locale.
func bindLocale(tmpl *template.Template, cats Catalogs, locale string) *template.Template {
	cat := cats[locale]
	return tmpl.Funcs(template.FuncMap{
		"t":                    cat.T,
		"tm":                   cat.Message,
		"streamTimelineStatus": cat.StreamTimelineStatus,
		"streamFilterStatus":   cat.StreamFilterStatus,
		"taskStatus":           cat.TaskStatus,
		"shortDay":             cat.ShortDay,
		"lang":                 func() string { return locale },
		"locales": func() []TemplateLocale {
			return chromeLocales(locale)
		},
		"localeIcon": func() string {
			return chromeLocaleIcon(locale)
		},
		"render": func(name string, data any) (template.HTML, error) {
			return renderTemplate(tmpl, name, data)
		},
	})
}

// localizeTemplates must run before the base set executes: html/template
// refuses to Clone afterwards.
func localizeTemplates(base *template.Template, cats Catalogs) (map[string]*template.Template, error) {
	out := make(map[string]*template.Template, len(supportedLocales))
	for _, locale := range supportedLocales {
		clone, err := base.Clone()
		if err != nil {
			return nil, fmt.Errorf("clone templates for %s: %w", locale, err)
		}
		out[locale] = bindLocale(clone, cats, locale)
	}
	return out, nil
}

func (s *Server) tmplFor(r *http.Request) *template.Template {
	if tmpl, ok := s.tmplByLocale[localeFromRequest(r)]; ok {
		return tmpl
	}
	return s.tmpl
}

// renderStatus sets Vary and the locale cookie before WriteHeader: headers set
// after it are silently dropped, which is why handlers must not write the status
// themselves.
func (s *Server) renderStatus(w http.ResponseWriter, r *http.Request, status int, name string, data any) error {
	// The page's language comes from these request headers, so a shared cache
	// must not serve one visitor's language to another.
	w.Header().Add("Vary", "Cookie")
	w.Header().Add("Vary", "Accept-Language")
	// Paraglide in /app writes the cookie with whatever it resolved, English
	// fallback included; matching it keeps both surfaces on one language.
	if r != nil && !hasLocaleCookie(r) {
		writeLocaleCookie(w, r, localeFromRequest(r))
	}
	if status != http.StatusOK {
		w.WriteHeader(status)
	}
	return s.tmplFor(r).ExecuteTemplate(w, name, data)
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, name string, data any) error {
	return s.renderStatus(w, r, http.StatusOK, name, data)
}

func (s *Server) catalogFor(r *http.Request) (Catalog, bool) {
	if s == nil || s.catalogs == nil {
		return nil, false
	}
	cat, ok := s.catalogs[localeFromRequest(r)]
	return cat, ok
}

func (s *Server) message(r *http.Request, m Message) string {
	cat, ok := s.catalogFor(r)
	if !ok {
		return firstNonEmpty(m.Key, m.Text)
	}
	return cat.Message(m)
}

func (s *Server) msg(r *http.Request, key string, args ...any) string {
	cat, ok := s.catalogFor(r)
	if !ok {
		return key
	}
	return cat.T(key, args...)
}

const (
	homeErrorQueryKey        = "home_error"
	homeConfirmationQueryKey = "home_confirmation"
	flashDetailQueryKey      = "flash_detail"
)

// Flash codes arrive in the URL, so only catalog keys count: anything else
// would let a crafted link put its own text in a toast.
func (s *Server) flashCodeFromURL(r *http.Request, param string) string {
	if r == nil || r.URL == nil {
		return ""
	}
	code := strings.TrimSpace(r.URL.Query().Get(param))
	if code == "" {
		return ""
	}
	cat, ok := s.catalogFor(r)
	if !ok || !cat.Has(code) {
		return ""
	}
	return code
}

func (s *Server) flashMessage(r *http.Request, code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return ""
	}
	if detail := s.flashCodeFromURL(r, flashDetailQueryKey); detail != "" {
		return s.message(r, catalogMessage(code, "detail", s.message(r, catalogMessage(detail))))
	}
	return s.message(r, catalogMessage(code))
}

func hasLocaleCookie(r *http.Request) bool {
	c, err := r.Cookie(localeCookie)
	if err != nil {
		return false
	}
	_, ok := supportedLocale(c.Value)
	return ok
}

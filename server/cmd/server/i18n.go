package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

const (
	defaultLocale = "it"
	localeCookie  = "PARAGLIDE_LOCALE"
	// Dir is relative to cwd, like templateGlobPatterns.
	messagesDir = "messages"
	// Same inlang envelope as app/messages; not a message.
	catalogSchemaKey = "$schema"
)

var supportedLocales = []string{"it", "en"}

func chromeLocaleLabelKey(code string) string {
	return "chrome_locale_" + code
}

func chromeLocaleIcon(code string) string {
	return "icon-flag-" + code
}

// TemplateLocale is one row in the chrome locale menu (bound to the active locale).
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

func streamTimelineStatusCatalogKey(status string) string {
	switch strings.TrimSpace(status) {
	case "available", "pending", "locked", "idle", "done", "terminated":
		return "stream_status_" + strings.TrimSpace(status)
	default:
		return ""
	}
}

func streamFilterStatusCatalogKey(status string) string {
	switch strings.TrimSpace(status) {
	case "all", "available", "active", "done", "terminated":
		return "stream_filter_status_" + strings.TrimSpace(status)
	default:
		return streamTimelineStatusCatalogKey(status)
	}
}

func catalogStatusLabel(cat Catalog, key string, status string) string {
	if key == "" {
		return strings.TrimSpace(status)
	}
	return cat.T(key)
}

// StreamTimelineStatus labels timeline/substep status codes (aligned with /app).
func (c Catalog) StreamTimelineStatus(status string) string {
	return catalogStatusLabel(c, streamTimelineStatusCatalogKey(status), status)
}

// StreamFilterStatus labels stream dashboard filters and instance cards.
func (c Catalog) StreamFilterStatus(status string) string {
	return catalogStatusLabel(c, streamFilterStatusCatalogKey(status), status)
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

func localeFromRequest(r *http.Request) string {
	if r == nil {
		return defaultLocale
	}
	if c, err := r.Cookie(localeCookie); err == nil {
		for _, locale := range supportedLocales {
			if c.Value == locale {
				return locale
			}
		}
	}
	return defaultLocale
}

// bindLocale registers the locale-bound funcs on tmpl. render must close over
// tmpl itself: a clone executing partials through the base set would use the
// wrong locale.
func bindLocale(tmpl *template.Template, cats Catalogs, locale string) *template.Template {
	cat := cats[locale]
	return tmpl.Funcs(template.FuncMap{
		"t":                   cat.T,
		"streamTimelineStatus": cat.StreamTimelineStatus,
		"streamFilterStatus":   cat.StreamFilterStatus,
		"lang":         func() string { return locale },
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

func localeNextStructField(structVal reflect.Value) (reflect.Value, bool) {
	if structVal.Kind() != reflect.Struct {
		return reflect.Value{}, false
	}
	if f := structVal.FieldByName("LocaleNext"); f.IsValid() && f.Kind() == reflect.String {
		return f, true
	}
	nested := structVal.FieldByName("PageBase")
	if nested.IsValid() && nested.Kind() == reflect.Struct {
		if f := nested.FieldByName("LocaleNext"); f.IsValid() && f.Kind() == reflect.String {
			return f, true
		}
	}
	return reflect.Value{}, false
}

func writeLocaleNext(structVal reflect.Value, next string) bool {
	if f := structVal.FieldByName("LocaleNext"); f.IsValid() && f.CanSet() && f.Kind() == reflect.String {
		f.SetString(next)
		return true
	}
	nested := structVal.FieldByName("PageBase")
	if nested.IsValid() && nested.CanSet() && nested.Kind() == reflect.Struct {
		if f := nested.FieldByName("LocaleNext"); f.IsValid() && f.CanSet() && f.Kind() == reflect.String {
			f.SetString(next)
			return true
		}
	}
	return false
}

func ensureLocaleNext(r *http.Request, data any) any {
	if r == nil {
		return data
	}
	next := localeNextFromRequest(r)
	if next == "" {
		return data
	}
	val := reflect.ValueOf(data)
	orig := val
	for val.Kind() == reflect.Pointer {
		if val.IsNil() {
			return data
		}
		val = val.Elem()
	}
	if val.Kind() != reflect.Struct {
		return data
	}
	localeNext, ok := localeNextStructField(val)
	if !ok || strings.TrimSpace(localeNext.String()) != "" {
		return data
	}
	if orig.Kind() == reflect.Pointer && orig.Elem().CanSet() {
		writeLocaleNext(orig.Elem(), next)
		return data
	}
	cp := reflect.New(val.Type()).Elem()
	cp.Set(val)
	writeLocaleNext(cp, next)
	return cp.Interface()
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, name string, data any) error {
	return s.tmplFor(r).ExecuteTemplate(w, name, ensureLocaleNext(r, data))
}

func (s *Server) msg(r *http.Request, key string, args ...any) string {
	if s == nil || s.catalogs == nil {
		return key
	}
	locale := localeFromRequest(r)
	cat, ok := s.catalogs[locale]
	if !ok {
		return key
	}
	return cat.T(key, args...)
}

const (
	homeErrorQueryKey        = "home_error"
	homeConfirmationQueryKey = "home_confirmation"
)

func (s *Server) flashCodeMessage(r *http.Request, param string) string {
	if s == nil || r == nil || r.URL == nil {
		return ""
	}
	code := strings.TrimSpace(r.URL.Query().Get(param))
	if code == "" {
		return ""
	}
	args := flashPlaceholderArgs(r)
	if len(args) == 0 {
		return s.msg(r, code)
	}
	return s.msg(r, code, args...)
}

func flashPlaceholderArgs(r *http.Request) []any {
	if r == nil || r.URL == nil {
		return nil
	}
	detail := strings.TrimSpace(r.URL.Query().Get("flash_detail"))
	if detail == "" {
		return nil
	}
	return []any{"detail", detail}
}

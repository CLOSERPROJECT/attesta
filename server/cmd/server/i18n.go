package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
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
		"t":    cat.T,
		"lang": func() string { return locale },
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

func (s *Server) msg(r *http.Request, key string, args ...any) string {
	return s.catalogs[localeFromRequest(r)].T(key, args...)
}

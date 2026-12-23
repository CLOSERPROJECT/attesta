// Package page draws the pages of the server in the language of the visitor, and holds
// what they all share: the frame, links, breadcrumbs, page numbers and flash messages.
// It knows no area; an area brings its own template functions to Load.
package page

import (
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
)

// Settings is what all pages have in common, whoever asks for them.
type Settings struct {
	Files            fs.FS  // the folder with templates/ and messages/
	Assets           string // the folder with the built scripts and styles
	BuildVersion     string
	ViteDevServer    string // serves the scripts and styles in place of assets; empty in production
	TurnstileSiteKey string // empty: no Turnstile on the page
	PublicOrigin     string // empty: the origin of the request
}

// Site draws every page of the server, in the language of the visitor.
type Site struct {
	settings  Settings
	catalogs  catalogs
	templates map[string]*template.Template // by language
	assets    http.Handler
	members   Members
	worklist  Worklist
}

// Load reads messages and templates. Each area brings the functions that only its own
// templates call.
func Load(settings Settings, areas ...template.FuncMap) (*Site, error) {
	messages, err := loadCatalogs(settings.Files, "messages")
	if err != nil {
		return nil, err
	}
	site := &Site{
		settings:  settings,
		catalogs:  messages,
		templates: make(map[string]*template.Template, len(Languages)),
		assets:    http.StripPrefix("/static/", http.FileServer(http.Dir(settings.Assets))),
	}
	for _, locale := range Languages {
		tmpl := template.New("").Funcs(sharedTemplateFuncs())
		for _, funcs := range areas {
			tmpl.Funcs(funcs)
		}
		bindLanguage(tmpl, messages[locale], locale)
		site.templates[locale], err = tmpl.ParseFS(settings.Files, "templates/*.html", "templates/pages/*.html", "templates/components/*.html")
		if err != nil {
			return nil, fmt.Errorf("parse templates: %w", err)
		}
	}
	return site, nil
}

type Base struct {
	AccountMenu
	Attention
	Body string
	// Title goes before "Attesta" in the browser tab.
	Title            string
	BuildVersion     string
	ViteDevServer    string
	TurnstileSiteKey string
	WorkflowName     string
	UserEmail        string
	IsPlatformAdmin  bool
	LocaleNext       string
}

// Base is the frame of a page for somebody who is not signed in. body names the template
// that layout.html puts in the middle.
func (s *Site) Base(r *http.Request, body string) Base {
	return Base{
		Body:             body,
		BuildVersion:     s.settings.BuildVersion,
		ViteDevServer:    s.settings.ViteDevServer,
		TurnstileSiteKey: s.settings.TurnstileSiteKey,
		LocaleNext:       localeNext(r),
	}
}

func (s *Site) Render(w http.ResponseWriter, r *http.Request, name string, data any) error {
	return s.RenderStatus(w, r, http.StatusOK, name, data)
}

// RenderStatus sets Vary and the locale cookie before WriteHeader: headers set
// after it are silently dropped, which is why handlers must not write the status
// themselves.
func (s *Site) RenderStatus(w http.ResponseWriter, r *http.Request, status int, name string, data any) error {
	// The page's language comes from these request headers, so a shared cache
	// must not serve one visitor's language to another.
	w.Header().Add("Vary", "Cookie")
	w.Header().Add("Vary", "Accept-Language")
	// Paraglide in /app writes the cookie with whatever it resolved, English
	// fallback included; matching it keeps both surfaces on one language.
	if r != nil && !hasLanguageCookie(r) {
		writeLanguageCookie(w, r, Language(r))
	}
	if status != http.StatusOK {
		w.WriteHeader(status)
	}
	return s.templates[Language(r)].ExecuteTemplate(w, name, data)
}

// Text is one message in the language of r.
func (s *Site) Text(r *http.Request, key string, args ...any) string {
	return s.catalogs[Language(r)].T(key, args...)
}

func (s *Site) SetLanguage(w http.ResponseWriter, r *http.Request) {
	next := NextPath(r, "/")
	if lang, ok := KnownLanguage(r.URL.Query().Get("lang")); ok {
		writeLanguageCookie(w, r, lang)
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (s *Site) Assets(w http.ResponseWriter, r *http.Request) {
	s.assets.ServeHTTP(w, r)
}

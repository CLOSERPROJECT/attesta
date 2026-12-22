package main

import (
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
)

// siteSettings is what all pages have in common, whoever asks for them.
type siteSettings struct {
	files            fs.FS  // the folder with templates/ and messages/
	assets           string // the folder with the built scripts and styles
	buildVersion     string
	viteDevServer    string // serves the scripts and styles in place of assets; empty in production
	turnstileSiteKey string // empty: no Turnstile on the page
	publicOrigin     string // empty: the origin of the request
}

// Site draws every page of the server, in the language of the visitor.
type Site struct {
	settings  siteSettings
	catalogs  Catalogs
	templates map[string]*template.Template // by language
	assets    http.Handler
}

// loadSite reads messages and templates. Each area brings the functions that only its own
// templates call.
func loadSite(settings siteSettings, areas ...template.FuncMap) (*Site, error) {
	catalogs, err := loadCatalogs(settings.files, "messages")
	if err != nil {
		return nil, err
	}
	site := &Site{
		settings:  settings,
		catalogs:  catalogs,
		templates: make(map[string]*template.Template, len(supportedLocales)),
		assets:    http.StripPrefix("/static/", http.FileServer(http.Dir(settings.assets))),
	}
	for _, locale := range supportedLocales {
		tmpl := template.New("").Funcs(sharedTemplateFuncs())
		for _, funcs := range areas {
			tmpl.Funcs(funcs)
		}
		bindLocale(tmpl, catalogs[locale], locale)
		site.templates[locale], err = tmpl.ParseFS(settings.files, "templates/*.html", "templates/pages/*.html", "templates/components/*.html")
		if err != nil {
			return nil, fmt.Errorf("parse templates: %w", err)
		}
	}
	return site, nil
}

type PageBase struct {
	Body string
	// Title goes before "Attesta" in the browser tab.
	Title                   string
	BuildVersion            string
	ViteDevServer           string
	TurnstileSiteKey        string
	WorkflowName            string
	UserEmail               string
	IsPlatformAdmin         bool
	ShowAdminLink           bool
	ShowMyOrgLink           bool
	ShowAccountSettings     bool
	AccountOrgName          string
	LeavePath               string
	CanLeave                bool
	LeaveReason             string
	ShowLogout              bool
	HasAttention            bool
	HasJoinRequestAttention bool
	HasOrgCreationAttention bool
	LocaleNext              string
}

// Base is the frame of a page for somebody who is not signed in. body names the template
// that layout.html puts in the middle.
func (s *Site) Base(r *http.Request, body string) PageBase {
	return PageBase{
		Body:             body,
		BuildVersion:     s.settings.buildVersion,
		ViteDevServer:    s.settings.viteDevServer,
		TurnstileSiteKey: s.settings.turnstileSiteKey,
		LocaleNext:       localeNextFromRequest(r),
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
	if r != nil && !hasLocaleCookie(r) {
		writeLocaleCookie(w, r, localeFromRequest(r))
	}
	if status != http.StatusOK {
		w.WriteHeader(status)
	}
	return s.templates[localeFromRequest(r)].ExecuteTemplate(w, name, data)
}

// Text is one message in the language of r.
func (s *Site) Text(r *http.Request, key string, args ...any) string {
	return s.catalogs[localeFromRequest(r)].T(key, args...)
}

func (s *Site) SetLanguage(w http.ResponseWriter, r *http.Request) {
	next := safeNextPath(r, "/")
	if lang, ok := supportedLocale(r.URL.Query().Get("lang")); ok {
		writeLocaleCookie(w, r, lang)
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (s *Site) Assets(w http.ResponseWriter, r *http.Request) {
	s.assets.ServeHTTP(w, r)
}

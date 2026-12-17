package main

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"text/template/parse"
)

func TestCatalogsHaveSameKeysAndNoEmptyValues(t *testing.T) {
	cats := loadTestCatalogs(t)
	for _, locale := range supportedLocales {
		for key, val := range cats[locale] {
			if strings.TrimSpace(val) == "" {
				t.Errorf("%s: key %q is empty", locale, key)
			}
			for _, other := range supportedLocales {
				if _, ok := cats[other][key]; !ok {
					t.Errorf("key %q in %s but missing in %s", key, locale, other)
				}
			}
		}
	}
}

func TestCatalogLookup(t *testing.T) {
	c := Catalog{"hello": "Ciao {name}, {name}!"}
	if got := c.T("hello", "name", "Ada"); got != "Ciao Ada, Ada!" {
		t.Fatalf("T = %q", got)
	}
	if got := c.T("nope"); got != "nope" {
		t.Fatalf("missing key = %q, want the key", got)
	}
}

func TestLocaleFromRequestNilRequest(t *testing.T) {
	if got := localeFromRequest(nil); got != defaultLocale {
		t.Fatalf("nil request locale = %q, want %q", got, defaultLocale)
	}
}

func TestLoadCatalogsErrors(t *testing.T) {
	dir := t.TempDir()
	_, err := loadCatalogs(dir)
	if err == nil {
		t.Fatal("expected error for missing catalog files")
	}
	if err := os.WriteFile(filepath.Join(dir, "it.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "en.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = loadCatalogs(dir)
	if err == nil {
		t.Fatal("expected parse error for invalid it.json")
	}
}

func TestChromeLocaleKeysByConvention(t *testing.T) {
	for _, code := range supportedLocales {
		for _, row := range chromeLocales(code) {
			if row.Code != code {
				continue
			}
			if row.LabelKey != chromeLocaleLabelKey(code) {
				t.Fatalf("LabelKey = %q, want %q", row.LabelKey, chromeLocaleLabelKey(code))
			}
			if row.Icon != chromeLocaleIcon(code) {
				t.Fatalf("Icon = %q, want %q", row.Icon, chromeLocaleIcon(code))
			}
		}
	}
}

func TestChromeLocalesMarksCurrent(t *testing.T) {
	got := chromeLocales("en")
	var current int
	for _, row := range got {
		if row.Current {
			current++
		}
		if row.Code == "en" && !row.Current {
			t.Fatal("expected en to be current")
		}
		if row.Code == "it" && row.Current {
			t.Fatal("expected it not to be current")
		}
	}
	if current != 1 {
		t.Fatalf("expected exactly one current locale, got %d", current)
	}
}

func TestServerMsgAndTmplFor(t *testing.T) {
	cats := loadTestCatalogs(t)
	server := &Server{
		catalogs:     cats,
		tmplByLocale: map[string]*template.Template{"it": template.New("it")},
		tmpl:         template.New("default"),
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: localeCookie, Value: "it"})
	if server.tmplFor(req) != server.tmplByLocale["it"] {
		t.Fatal("expected it template")
	}
	reqUnknown := httptest.NewRequest(http.MethodGet, "/", nil)
	reqUnknown.AddCookie(&http.Cookie{Name: localeCookie, Value: "xx"})
	if server.tmplFor(reqUnknown) != server.tmpl {
		t.Fatal("expected fallback template for unknown cookie locale")
	}
	if got := server.msg(req, "chrome_locale_en"); got != cats["it"].T("chrome_locale_en") {
		t.Fatalf("msg = %q", got)
	}
}

func TestLocaleFromRequest(t *testing.T) {
	for _, tc := range []struct {
		name, cookie, acceptLanguage, want string
	}{
		{"nothing set", "", "", "en"},
		{"cookie en", "en", "", "en"},
		{"cookie it", "it", "", "it"},
		{"unsupported cookie falls back", "fr", "", "en"},
		{"cookie beats browser", "en", "it-IT,it;q=0.9", "en"},
		{"browser region tag", "", "it-CH", "it"},
		{"unsupported cookie then browser", "fr", "it", "it"},
		{"first supported browser language", "", "fr-FR,fr;q=0.9,it;q=0.8,en;q=0.7", "it"},
		{"q-values outrank order", "", "en;q=0.5,it;q=0.9", "it"},
		{"q=0 is refused", "", "it;q=0,fr", "en"},
		{"wildcard ignored", "", "*", "en"},
		{"unsupported browser", "", "de-DE,fr", "en"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: localeCookie, Value: tc.cookie})
			}
			if tc.acceptLanguage != "" {
				req.Header.Set("Accept-Language", tc.acceptLanguage)
			}
			if got := localeFromRequest(req); got != tc.want {
				t.Errorf("locale = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRenderVariesByLocaleHeaders(t *testing.T) {
	byLocale, _ := parseTestLocaleTemplates(t)
	server := &Server{tmplByLocale: byLocale}
	server.tmpl = server.tmplByLocale[defaultLocale]
	for _, status := range []int{http.StatusOK, http.StatusBadRequest} {
		req := httptest.NewRequest(http.MethodGet, "/account", nil)
		rec := httptest.NewRecorder()
		if err := server.renderStatus(rec, req, status, "layout.html", server.pageBase(req, "", "", "")); err != nil {
			t.Fatalf("renderStatus(%d) error = %v", status, err)
		}
		if rec.Code != status {
			t.Errorf("status = %d, want %d", rec.Code, status)
		}
		vary := rec.Header().Values("Vary")
		for _, want := range []string{"Cookie", "Accept-Language"} {
			if !slices.Contains(vary, want) {
				t.Errorf("status %d: Vary = %v, missing %q", status, vary, want)
			}
		}
	}
}

func TestRenderPersistsDetectedLocale(t *testing.T) {
	byLocale, _ := parseTestLocaleTemplates(t)
	server := &Server{tmplByLocale: byLocale}
	server.tmpl = server.tmplByLocale[defaultLocale]
	for _, tc := range []struct {
		name           string
		cookie         string
		acceptLanguage string
		status         int
		want           string // empty: no Set-Cookie expected
	}{
		{name: "accept-language", acceptLanguage: "it", status: http.StatusOK, want: "it"},
		{name: "english fallback", status: http.StatusOK, want: "en"},
		{name: "error status", acceptLanguage: "it", status: http.StatusBadRequest, want: "it"},
		{name: "valid cookie kept", cookie: "en", acceptLanguage: "it", status: http.StatusOK},
		{name: "invalid cookie replaced", cookie: "xx", acceptLanguage: "it", status: http.StatusOK, want: "it"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/account", nil)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: localeCookie, Value: tc.cookie})
			}
			if tc.acceptLanguage != "" {
				req.Header.Set("Accept-Language", tc.acceptLanguage)
			}
			rec := httptest.NewRecorder()
			if err := server.renderStatus(rec, req, tc.status, "layout.html", server.pageBase(req, "", "", "")); err != nil {
				t.Fatalf("renderStatus() error = %v", err)
			}
			var got string
			for _, c := range rec.Result().Cookies() {
				if c.Name == localeCookie {
					got = c.Value
				}
			}
			if got != tc.want {
				t.Errorf("Set-Cookie %s = %q, want %q", localeCookie, got, tc.want)
			}
		})
	}
}

func TestTemplateTranslationKeysExistInEveryCatalog(t *testing.T) {
	cats := loadTestCatalogs(t)
	tmpl := parseTestTemplates(t)

	seen := map[string]bool{}
	for _, tpl := range tmpl.Templates() {
		if tpl.Tree == nil {
			continue
		}
		for _, key := range translationKeys(tpl.Tree.Root) {
			seen[key] = true
		}
	}
	if len(seen) == 0 {
		t.Fatal("found no t calls; the walker is probably broken")
	}
	for key := range seen {
		for _, locale := range supportedLocales {
			if _, ok := cats[locale][key]; !ok {
				t.Errorf("template uses t %q but %s catalog lacks it", key, locale)
			}
		}
	}
}

func translationKeys(node parse.Node) []string {
	var keys []string
	var walkNode func(parse.Node)
	walkList := func(l *parse.ListNode) {
		if l != nil {
			walkNode(l)
		}
	}
	walkPipe := func(p *parse.PipeNode) {
		if p != nil {
			walkNode(p)
		}
	}
	walkNode = func(n parse.Node) {
		switch n := n.(type) {
		case *parse.ListNode:
			for _, child := range n.Nodes {
				walkNode(child)
			}
		case *parse.ActionNode:
			walkPipe(n.Pipe)
		case *parse.IfNode:
			walkPipe(n.Pipe)
			walkList(n.List)
			walkList(n.ElseList)
		case *parse.RangeNode:
			walkPipe(n.Pipe)
			walkList(n.List)
			walkList(n.ElseList)
		case *parse.WithNode:
			walkPipe(n.Pipe)
			walkList(n.List)
			walkList(n.ElseList)
		case *parse.TemplateNode:
			walkPipe(n.Pipe)
		case *parse.PipeNode:
			for _, cmd := range n.Cmds {
				walkNode(cmd)
			}
		case *parse.CommandNode:
			if len(n.Args) >= 2 {
				if id, ok := n.Args[0].(*parse.IdentifierNode); ok && id.Ident == "t" {
					if s, ok := n.Args[1].(*parse.StringNode); ok {
						keys = append(keys, s.Text)
					}
				}
			}
			for _, arg := range n.Args {
				walkNode(arg)
			}
		}
	}
	walkNode(node)
	return keys
}

func TestHandlePublicHomeLocalizesByCookie(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	byLocale, cats := parseTestLocaleTemplates(t)
	server := &Server{
		store:        store,
		configDir:    t.TempDir(),
		tmplByLocale: byLocale,
		catalogs:     cats,
	}
	server.tmpl = server.tmplByLocale[defaultLocale]

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: localeCookie, Value: "en"})
	rec := httptest.NewRecorder()
	server.handlePublicHome(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<html lang="en">`,
		`id="locale-menu"`,
		`icon-flag-en`,
		`/locale?lang=it`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in body:\n%s", want, body)
		}
	}
}

var writeHeaderBeforeRender = regexp.MustCompile(`w\.WriteHeader\([^)]*\)\s*\n\s*(_ = |if err := )?s\.render\(`)

func TestProductionHandlersUseRenderEntrypoint(t *testing.T) {
	dir := "."
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".go") || strings.HasSuffix(ent.Name(), "_test.go") {
			continue
		}
		if ent.Name() == "i18n.go" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, ent.Name()))
		if err != nil {
			t.Fatal(err)
		}
		s := string(raw)
		if strings.Contains(s, "s.tmpl.ExecuteTemplate") || strings.Contains(s, "s.tmplFor(r).ExecuteTemplate") {
			t.Errorf("%s: handler should use s.render, not ExecuteTemplate on s.tmpl/tmplFor", ent.Name())
		}
		if writeHeaderBeforeRender.MatchString(s) {
			t.Errorf("%s: w.WriteHeader before s.render drops Vary and the locale cookie; use s.renderStatus", ent.Name())
		}
	}
}

func TestToastErrorMessageResolvesCatalogCode(t *testing.T) {
	server := &Server{catalogs: loadTestCatalogs(t)}
	req := httptest.NewRequest(http.MethodGet, "/?"+toastErrorQueryKey+"="+toastInstanceNameRequiredCode, nil)
	got := server.flashMessage(req, server.flashCodeFromURL(req, toastErrorQueryKey))
	want := loadTestCatalogs(t)[defaultLocale].T(toastInstanceNameRequiredCode)
	if got != want {
		t.Fatalf("flashMessage(toast) = %q, want %q", got, want)
	}
}

func TestPageBaseSetsToastErrorFromFlash(t *testing.T) {
	server := &Server{catalogs: loadTestCatalogs(t)}
	req := httptest.NewRequest(http.MethodGet, "/?"+toastErrorQueryKey+"="+toastInstanceNameRequiredCode, nil)
	got := server.pageBase(req, "", "", "").ToastError
	want := loadTestCatalogs(t)[defaultLocale].T(toastInstanceNameRequiredCode)
	if got != want {
		t.Fatalf("pageBase.ToastError = %q, want %q", got, want)
	}
}

func TestCatalogStreamFilterStatus(t *testing.T) {
	cat := loadTestCatalogs(t)[defaultLocale]
	if got := cat.StreamFilterStatus("locked"); got != cat.StreamTimelineStatus("locked") {
		t.Fatalf("StreamFilterStatus(locked) = %q, want timeline label %q", got, cat.StreamTimelineStatus("locked"))
	}
	if got := cat.StreamFilterStatus("locked"); got == "" || got == "locked" {
		t.Fatalf("StreamFilterStatus(locked) = %q, want catalog timeline label", got)
	}
	if got := cat.StreamFilterStatus("active"); got == "" || got == "active" {
		t.Fatalf("StreamFilterStatus(active) = %q, want catalog label", got)
	}
}

func TestEndedEarlyChrome(t *testing.T) {
	for _, tc := range []struct {
		name, status, reason, wantKey, wantDetailKey, wantDetailText string
	}{
		{
			name:           "terminated with reason",
			status:         processStatusTerminated,
			reason:         "supplier cancelled",
			wantKey:        "stream_chrome_ended_early_title",
			wantDetailText: "supplier cancelled",
		},
		{
			name:          "terminated empty reason",
			status:        processStatusTerminated,
			wantKey:       "stream_chrome_ended_early_title",
			wantDetailKey: "stream_chrome_no_reason",
		},
		{
			name:          "skipped",
			status:        "skipped",
			reason:        "ignored",
			wantKey:       "stream_chrome_ended_early_title",
			wantDetailKey: "stream_substep_skipped_detail",
		},
		{
			name:   "non-match",
			status: "done",
			reason: "n/a",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gotKey, gotDetail := endedEarlyChrome(tc.status, tc.reason)
			if gotKey != tc.wantKey {
				t.Fatalf("reasonKey = %q, want %q", gotKey, tc.wantKey)
			}
			if gotDetail.Key != tc.wantDetailKey {
				t.Fatalf("detail.Key = %q, want %q", gotDetail.Key, tc.wantDetailKey)
			}
			if gotDetail.Text != tc.wantDetailText {
				t.Fatalf("detail.Text = %q, want %q", gotDetail.Text, tc.wantDetailText)
			}
		})
	}
}

func TestPageBaseSetsLocaleNextForLayout(t *testing.T) {
	byLocale, _ := parseTestLocaleTemplates(t)
	server := &Server{tmplByLocale: byLocale}
	server.tmpl = server.tmplByLocale[defaultLocale]

	req := httptest.NewRequest(http.MethodGet, "/account", nil)
	rec := httptest.NewRecorder()
	if err := server.render(rec, req, "layout.html", server.pageBase(req, "", "", "")); err != nil {
		t.Fatalf("render() error = %v", err)
	}
	if !strings.Contains(rec.Body.String(), `next=%2Faccount`) {
		t.Fatalf("expected locale next /account in body, got:\n%s", rec.Body.String())
	}
}

func TestFlashMessageResolvesOnlyCatalogKeys(t *testing.T) {
	cats := loadTestCatalogs(t)
	server := &Server{catalogs: cats}
	it := cats[defaultLocale]
	for _, tc := range []struct {
		name, query, want string
	}{
		{"known code", homeConfirmationQueryKey + "=" + paConfirmationOrganizationCreated, it.T(paConfirmationOrganizationCreated)},
		{"known code with known detail", homeConfirmationQueryKey + "=" + paConfirmationOrganizationCreatedNamed + "&" + flashDetailQueryKey + "=" + paConfirmationInviteSent,
			it.T(paConfirmationOrganizationCreatedNamed, "detail", it.T(paConfirmationInviteSent))},
		{"free text code", homeConfirmationQueryKey + "=Your+account+is+suspended", ""},
		{"free text detail is dropped", homeConfirmationQueryKey + "=" + paConfirmationOrganizationCreatedNamed + "&" + flashDetailQueryKey + "=call+555",
			it.T(paConfirmationOrganizationCreatedNamed)},
		{"missing", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/?"+tc.query, nil)
			if got := server.flashMessage(req, server.flashCodeFromURL(req, homeConfirmationQueryKey)); got != tc.want {
				t.Fatalf("flashMessage() = %q, want %q", got, tc.want)
			}
		})
	}
	req := httptest.NewRequest(http.MethodGet, "/?"+homeConfirmationQueryKey+"=anything", nil)
	if got := (&Server{}).flashMessage(req, (&Server{}).flashCodeFromURL(req, homeConfirmationQueryKey)); got != "" {
		t.Fatalf("flashMessage without catalogs = %q, want empty", got)
	}
}

func TestHandleLoginLocalizesByCookie(t *testing.T) {
	byLocale, cats := parseTestLocaleTemplates(t)
	server := &Server{
		tmplByLocale: byLocale,
		catalogs:     cats,
	}
	server.tmpl = server.tmplByLocale[defaultLocale]

	for _, tc := range []struct {
		name, cookie, lang, heading, forgot string
	}{
		{"default is English", "", "en", "<h1>Login</h1>", "Forgot password?"},
		{"Italian cookie", "it", "it", "<h1>Accedi</h1>", "Password dimenticata?"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/login", nil)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: localeCookie, Value: tc.cookie})
			}
			rec := httptest.NewRecorder()
			server.handleLogin(rec, req)

			body := rec.Body.String()
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d", rec.Code)
			}
			trigger := "IT"
			if tc.lang == "en" {
				trigger = "EN"
			}
			localeIdx := strings.Index(body, `id="locale-menu"`)
			themeIdx := strings.Index(body, `id="theme-toggle"`)
			if localeIdx < 0 || themeIdx < localeIdx {
				t.Errorf("expected locale menu before theme toggle in body:\n%s", body)
			} else if !strings.Contains(body[localeIdx:themeIdx], trigger) {
				t.Errorf("expected locale menu trigger %q in body:\n%s", trigger, body[localeIdx:themeIdx])
			}
			flagIcon := `icon-flag-it`
			if tc.lang == "en" {
				flagIcon = `icon-flag-en`
			}
			otherLang := "en"
			if tc.lang == "en" {
				otherLang = "it"
			}
			for _, want := range []string{
				`<html lang="` + tc.lang + `">`,
				tc.heading,
				tc.forgot,
				`id="locale-menu"`,
				flagIcon,
				`/locale?lang=` + otherLang,
				`next=%2Flogin`,
				`aria-current="true"`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("missing %q in body:\n%s", want, body)
				}
			}
		})
	}
}

func TestCatalogShortDay(t *testing.T) {
	cats := loadTestCatalogs(t)
	cases := []struct{ locale, in, want string }{
		{"it", "2026-12-16", "16 dic"},
		{"en", "2026-12-16", "16 Dec"},
		{"it", "2026-01-05", "5 gen"},
		{"en", "2026-03-31", "31 Mar"},
		{"it", "not a day", "not a day"},
		{"it", "", ""},
	}
	for _, tc := range cases {
		if got := cats[tc.locale].ShortDay(tc.in); got != tc.want {
			t.Fatalf("%s ShortDay(%q) = %q, want %q", tc.locale, tc.in, got, tc.want)
		}
	}
}

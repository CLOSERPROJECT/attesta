package main

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"text/template/parse"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestCatalogsHaveSameKeysAndNoEmptyValues(t *testing.T) {
	cats := messageFiles(t)
	for _, locale := range page.Languages {
		for key, val := range cats[locale] {
			if strings.TrimSpace(val) == "" {
				t.Errorf("%s: key %q is empty", locale, key)
			}
			for _, other := range page.Languages {
				if _, ok := cats[other][key]; !ok {
					t.Errorf("key %q in %s but missing in %s", key, locale, other)
				}
			}
		}
	}
}

func TestSiteDrawsInTheLanguageOfTheRequest(t *testing.T) {
	cats, site := loadTestCatalogs(t), testSite(t)
	for cookie, want := range map[string]string{"it": "it", "en": "en", "xx": page.DefaultLocale} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(&http.Cookie{Name: page.LocaleCookie, Value: cookie})
		if got := site.Text(req, "chrome_locale_en"); got != cats[want].T("chrome_locale_en") {
			t.Errorf("cookie %s: Text = %q", cookie, got)
		}
		rec := httptest.NewRecorder()
		if err := site.Render(rec, req, "layout.html", site.Base(req, "")); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(rec.Body.String(), `<html lang="`+want+`"`) {
			t.Errorf("cookie %s: page is not in %s", cookie, want)
		}
	}
}

func TestRenderVariesByLocaleHeaders(t *testing.T) {
	server := &Server{site: testSite(t)}
	for _, status := range []int{http.StatusOK, http.StatusBadRequest} {
		req := httptest.NewRequest(http.MethodGet, "/account", nil)
		rec := httptest.NewRecorder()
		if err := server.site.RenderStatus(rec, req, status, "layout.html", server.site.Base(req, "")); err != nil {
			t.Fatalf("RenderStatus(%d) error = %v", status, err)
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
	server := &Server{site: testSite(t)}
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
				req.AddCookie(&http.Cookie{Name: page.LocaleCookie, Value: tc.cookie})
			}
			if tc.acceptLanguage != "" {
				req.Header.Set("Accept-Language", tc.acceptLanguage)
			}
			rec := httptest.NewRecorder()
			if err := server.site.RenderStatus(rec, req, tc.status, "layout.html", server.site.Base(req, "")); err != nil {
				t.Fatalf("RenderStatus() error = %v", err)
			}
			var got string
			for _, c := range rec.Result().Cookies() {
				if c.Name == page.LocaleCookie {
					got = c.Value
				}
			}
			if got != tc.want {
				t.Errorf("Set-Cookie %s = %q, want %q", page.LocaleCookie, got, tc.want)
			}
		})
	}
}

func TestTemplateTranslationKeysExistInEveryCatalog(t *testing.T) {
	cats := messageFiles(t)

	seen := map[string]bool{}
	for _, tree := range templateTrees(t) {
		for _, key := range translationKeys(tree.Root) {
			seen[key] = true
		}
	}
	if len(seen) == 0 {
		t.Fatal("found no t calls; the walker is probably broken")
	}
	for key := range seen {
		for _, locale := range page.Languages {
			if _, ok := cats[locale][key]; !ok {
				t.Errorf("template uses t %q but %s catalog lacks it", key, locale)
			}
		}
	}
}

func templateTrees(t *testing.T) map[string]*parse.Tree {
	t.Helper()
	trees := map[string]*parse.Tree{}
	err := filepath.WalkDir(filepath.Join("..", "..", "templates"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".html" {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		tree := parse.New(entry.Name())
		tree.Mode = parse.SkipFuncCheck
		_, err = tree.Parse(string(raw), "", "", trees)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return trees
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
	store := taxonomy.NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := &Server{
		site:  testSite(t),
		store: store,
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: page.LocaleCookie, Value: "en"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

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

var writeHeaderBeforeRender = regexp.MustCompile(`w\.WriteHeader\([^)]*\)\s*\n\s*(_ = |if err := )?\w+(\.\w+)*\.Render\(`)

func TestProductionHandlersUseRenderEntrypoint(t *testing.T) {
	for _, path := range goSources(t) {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		s := string(raw)
		if name := filepath.Base(path); strings.Contains(s, ".ExecuteTemplate(") && name != "site.go" && name != "templates.go" {
			t.Errorf("%s: only Site executes a template; use Site.Render", path)
		}
		if writeHeaderBeforeRender.MatchString(s) {
			t.Errorf("%s: w.WriteHeader before Render drops Vary and the locale cookie; use RenderStatus", path)
		}
	}
	if !writeHeaderBeforeRender.MatchString("w.WriteHeader(400)\n\t_ = s.site.Render(w, r, name, view)") {
		t.Error("the pattern does not find what it looks for")
	}
}

func TestPageBaseSetsLocaleNextForLayout(t *testing.T) {
	server := &Server{site: testSite(t)}

	req := httptest.NewRequest(http.MethodGet, "/account", nil)
	rec := httptest.NewRecorder()
	if err := server.site.Render(rec, req, "layout.html", server.site.Base(req, "")); err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	if !strings.Contains(rec.Body.String(), `next=%2Faccount`) {
		t.Fatalf("expected locale next /account in body, got:\n%s", rec.Body.String())
	}
}

func TestFlashMessageResolvesOnlyCatalogKeys(t *testing.T) {
	cats := loadTestCatalogs(t)
	server := &Server{site: testSite(t)}
	it := cats[page.DefaultLocale]
	for _, tc := range []struct {
		name, query, want string
	}{
		{"known code", "home_confirmation" + "=" + paConfirmationOrganizationCreated, it.T(paConfirmationOrganizationCreated)},
		{"known code with known detail", "home_confirmation" + "=" + paConfirmationOrganizationCreatedNamed + "&" + page.FlashDetailQueryKey + "=" + paConfirmationInviteSent,
			it.T(paConfirmationOrganizationCreatedNamed, "detail", it.T(paConfirmationInviteSent))},
		{"free text code", "home_confirmation" + "=Your+account+is+suspended", ""},
		{"free text detail is dropped", "home_confirmation" + "=" + paConfirmationOrganizationCreatedNamed + "&" + page.FlashDetailQueryKey + "=call+555",
			it.T(paConfirmationOrganizationCreatedNamed)},
		{"missing", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/?"+tc.query, nil)
			if got := server.site.FlashText(req, server.site.FlashCode(req, "home_confirmation")); got != tc.want {
				t.Fatalf("FlashText() = %q, want %q", got, tc.want)
			}
		})
	}
	req := httptest.NewRequest(http.MethodGet, "/?"+"home_confirmation"+"=anything", nil)
	if got := (&page.Site{}).FlashText(req, (&page.Site{}).FlashCode(req, "home_confirmation")); got != "" {
		t.Fatalf("FlashText without catalogs = %q, want empty", got)
	}
}

func TestHandleLoginLocalizesByCookie(t *testing.T) {
	server := &Server{
		site: testSite(t),
	}

	for _, tc := range []struct {
		name, cookie, lang, heading, forgot string
	}{
		{"default is English", "", "en", "<h1>Login</h1>", "Forgot password?"},
		{"Italian cookie", "it", "it", "<h1>Accedi</h1>", "Password dimenticata?"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/login", nil)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: page.LocaleCookie, Value: tc.cookie})
			}
			rec := httptest.NewRecorder()
			testMux(server).ServeHTTP(rec, req)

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

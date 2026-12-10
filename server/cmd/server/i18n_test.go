package main

import (
	"net/http"
	"net/http/httptest"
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

func TestLocaleFromRequest(t *testing.T) {
	for cookie, want := range map[string]string{"": "it", "en": "en", "it": "it", "fr": "it"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: localeCookie, Value: cookie})
		}
		if got := localeFromRequest(req); got != want {
			t.Errorf("cookie %q: locale = %q, want %q", cookie, got, want)
		}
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

func TestHandleLoginLocalizesByCookie(t *testing.T) {
	server := &Server{
		tmplByLocale: parseTestLocaleTemplates(t),
		catalogs:     loadTestCatalogs(t),
	}
	server.tmpl = server.tmplByLocale[defaultLocale]

	for _, tc := range []struct {
		name, cookie, lang, heading, forgot string
	}{
		{"default is Italian", "", "it", "<h1>Accedi</h1>", "Password dimenticata?"},
		{"English cookie", "en", "en", "<h1>Login</h1>", "Forgot password?"},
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

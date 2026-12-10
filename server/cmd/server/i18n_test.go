package main

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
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
		tmplByLocale: map[string]*template.Template{"en": template.New("en")},
		tmpl:         template.New("default"),
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: localeCookie, Value: "en"})
	if server.tmplFor(req) == nil {
		t.Fatal("expected en template")
	}
	reqEn := httptest.NewRequest(http.MethodGet, "/", nil)
	reqEn.AddCookie(&http.Cookie{Name: localeCookie, Value: "xx"})
	if server.tmplFor(reqEn) != server.tmpl {
		t.Fatal("expected fallback template for unknown cookie locale")
	}
	if got := server.msg(req, "chrome_locale_en"); got != cats["en"].T("chrome_locale_en") {
		t.Fatalf("msg = %q", got)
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
	}
}

func TestToastErrorMessageResolvesCatalogCode(t *testing.T) {
	server := &Server{catalogs: loadTestCatalogs(t)}
	req := httptest.NewRequest(http.MethodGet, "/?"+toastErrorQueryKey+"="+toastInstanceNameRequiredCode, nil)
	got := server.flashCodeMessage(req, toastErrorQueryKey)
	want := loadTestCatalogs(t)[defaultLocale].T(toastInstanceNameRequiredCode)
	if got != want {
		t.Fatalf("flashCodeMessage(toast) = %q, want %q", got, want)
	}
}

func TestEnsureLocaleNextFillsEmptyAndPreservesPreset(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/streams/demo?filter=active", nil)

	empty := LoginView{PageBase: PageBase{Body: "login_body"}}
	got := ensureLocaleNext(req, empty).(LoginView)
	if got.LocaleNext != "/streams/demo?filter=active" {
		t.Fatalf("empty LocaleNext = %q, want encoded current path", got.LocaleNext)
	}

	preset := LoginView{PageBase: PageBase{Body: "login_body", LocaleNext: "/login?x=1"}}
	gotPreset := ensureLocaleNext(req, preset).(LoginView)
	if gotPreset.LocaleNext != "/login?x=1" {
		t.Fatalf("preset LocaleNext = %q, want unchanged", gotPreset.LocaleNext)
	}

	ptr := &LoginView{PageBase: PageBase{Body: "login_body"}}
	gotPtr := ensureLocaleNext(req, ptr).(*LoginView)
	if gotPtr.LocaleNext != "/streams/demo?filter=active" {
		t.Fatalf("pointer LocaleNext = %q, want encoded current path", gotPtr.LocaleNext)
	}
	if ensureLocaleNext(req, "not-a-struct") != "not-a-struct" {
		t.Fatal("expected non-struct data unchanged")
	}
	if ensureLocaleNext(nil, empty).(LoginView).LocaleNext != "" {
		t.Fatal("expected nil request to leave LocaleNext empty")
	}
}

func TestStreamFilterStatusCatalogKeyAndFlashArgs(t *testing.T) {
	if got := streamFilterStatusCatalogKey("pending"); got != "stream_status_pending" {
		t.Fatalf("filter fallback key = %q", got)
	}
	if got := streamFilterStatusCatalogKey("active"); got != "stream_filter_status_active" {
		t.Fatalf("filter key = %q", got)
	}
	if got := testFilterStatusLabel(t, "active"); got == "" || got == "active" {
		t.Fatalf("testFilterStatusLabel(active) = %q, want catalog label", got)
	}
	if flashPlaceholderArgs(nil) != nil {
		t.Fatal("expected nil args for nil request")
	}
	req := httptest.NewRequest(http.MethodGet, "/?flash_detail=Acme", nil)
	args := flashPlaceholderArgs(req)
	if len(args) != 2 || args[0] != "detail" || args[1] != "Acme" {
		t.Fatalf("flashPlaceholderArgs = %#v", args)
	}
	server := &Server{catalogs: loadTestCatalogs(t)}
	confirmReq := httptest.NewRequest(http.MethodGet, "/?"+homeConfirmationQueryKey+"="+paConfirmationOrganizationCreatedNamed+"&flash_detail=Acme", nil)
	got := adminLocalizedConfirmation(server, confirmReq, paConfirmationOrganizationCreatedNamed)
	want := server.msg(confirmReq, paConfirmationOrganizationCreatedNamed, "detail", "Acme")
	if got != want {
		t.Fatalf("adminLocalizedConfirmation = %q, want %q", got, want)
	}
}

func TestWriteLocaleNextNamedPageBaseAndMiss(t *testing.T) {
	type namedPageBase struct {
		PageBase PageBase
	}
	named := namedPageBase{}
	namedVal := reflect.ValueOf(&named).Elem()
	if !writeLocaleNext(namedVal, "/named") {
		t.Fatal("expected write via named PageBase field")
	}
	if named.PageBase.LocaleNext != "/named" {
		t.Fatalf("named PageBase.LocaleNext = %q", named.PageBase.LocaleNext)
	}
	if _, ok := localeNextStructField(namedVal); !ok {
		t.Fatal("expected localeNextStructField to find nested LocaleNext")
	}
	if writeLocaleNext(reflect.ValueOf(struct{ X int }{1}), "/nope") {
		t.Fatal("expected miss for struct without LocaleNext")
	}
	if _, ok := localeNextStructField(reflect.ValueOf(42)); ok {
		t.Fatal("expected miss for non-struct")
	}
}

func TestRenderFillsEmptyLocaleNext(t *testing.T) {
	byLocale, _ := parseTestLocaleTemplates(t)
	server := &Server{tmplByLocale: byLocale}
	server.tmpl = server.tmplByLocale[defaultLocale]

	req := httptest.NewRequest(http.MethodGet, "/account", nil)
	rec := httptest.NewRecorder()
	view := PageBase{}
	if err := server.render(rec, req, "layout.html", view); err != nil {
		t.Fatalf("render() error = %v", err)
	}
	if !strings.Contains(rec.Body.String(), `next=%2Faccount`) {
		t.Fatalf("expected locale next /account in body, got:\n%s", rec.Body.String())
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

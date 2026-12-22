package main

import (
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/CLOSERPROJECT/attesta/server/internal/publicorigin"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

// Formatter-tolerant HTML match: collapse runs of whitespace and trim space
// next to tag boundaries so djLint wrapping does not break substring checks.
var (
	htmlSpaceAfterOpen   = regexp.MustCompile(`>\s+`)
	htmlSpaceBeforeClose = regexp.MustCompile(`\s+<`)
)

func compactHTML(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = htmlSpaceAfterOpen.ReplaceAllString(s, ">")
	s = htmlSpaceBeforeClose.ReplaceAllString(s, "<")
	return s
}

func assertContainsHTML(t testing.TB, body, want string) {
	t.Helper()
	if !strings.Contains(compactHTML(body), compactHTML(want)) {
		t.Fatalf("expected %q in HTML (whitespace-insensitive), got:\n%s", want, body)
	}
}

var readTestSites sync.Map // by public origin: reading all templates takes too long to do in every test

// testSite draws the real pages. Every call gives another one, so a test may greet with it.
func testSite(t testing.TB) *page.Site {
	t.Helper()
	origin := publicorigin.FromEnv()
	read, ok := readTestSites.Load(origin)
	if !ok {
		_, here, _, _ := runtime.Caller(0) // some tests change the working directory
		site, err := page.Load(page.Settings{
			Files: os.DirFS(filepath.Join(filepath.Dir(here), "..", "..")), Assets: "../web/dist", PublicOrigin: origin,
		}, areaTemplateFuncs()...)
		if err != nil {
			t.Fatal(err)
		}
		read, _ = readTestSites.LoadOrStore(origin, site)
	}
	site := *read.(*page.Site)
	return &site
}

// siteOf draws templates made up by a test, with keys for messages.
func siteOf(templates string) *page.Site {
	return siteWith(page.Settings{PublicOrigin: publicorigin.FromEnv()}, templates)
}

func siteWith(settings page.Settings, templates string) *page.Site {
	files := fstest.MapFS{}
	for name, content := range map[string]string{
		"messages/en.json": "{}", "messages/it.json": "{}",
		"templates/made-up.html": templates, "templates/pages/none.html": "", "templates/components/none.html": "",
	} {
		files[name] = &fstest.MapFile{Data: []byte(content)}
	}
	settings.Files = files
	site, err := page.Load(settings)
	if err != nil {
		panic(err)
	}
	return site
}

// inLanguage is the request of a visitor who chose locale.
func inLanguage(locale string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: page.LocaleCookie, Value: locale})
	return r
}

// siteMessages are the messages of a site in one language.
type siteMessages struct {
	site   *page.Site
	locale string
}

func (m siteMessages) T(key string, args ...any) string {
	return m.site.Text(inLanguage(m.locale), key, args...)
}

func (m siteMessages) Message(message page.Message) string {
	if message.Key == "" {
		return message.Text
	}
	return m.T(message.Key, message.Args...)
}

// siteTemplates draws one template by itself, in one language.
type siteTemplates struct {
	site   *page.Site
	locale string
}

func (d siteTemplates) ExecuteTemplate(w io.Writer, name string, data any) error {
	rec := httptest.NewRecorder()
	if err := d.site.Render(rec, inLanguage(d.locale), name, data); err != nil {
		return err
	}
	_, err := io.Copy(w, rec.Body)
	return err
}

func loadTestCatalogs(t testing.TB) map[string]siteMessages {
	t.Helper()
	_, byLocale := parseTestLocaleTemplates(t)
	return byLocale
}

func testCatalogT(t testing.TB, key string, args ...any) string {
	t.Helper()
	return loadTestCatalogs(t)[page.DefaultLocale].T(key, args...)
}

func parseTestTemplates(t testing.TB) siteTemplates {
	t.Helper()
	return siteTemplates{testSite(t), page.DefaultLocale}
}

func parseTestLocaleTemplates(t testing.TB) (map[string]siteTemplates, map[string]siteMessages) {
	t.Helper()
	site := testSite(t)
	templates, messages := map[string]siteTemplates{}, map[string]siteMessages{}
	for _, locale := range page.Languages {
		templates[locale], messages[locale] = siteTemplates{site, locale}, siteMessages{site, locale}
	}
	return templates, messages
}

func testCatalogInHTML(t testing.TB, key string) string {
	t.Helper()
	return html.EscapeString(testCatalogT(t, key))
}

// messageFiles are the messages as they are written, by language and key.
func messageFiles(t testing.TB) map[string]map[string]string {
	t.Helper()
	files := map[string]map[string]string{}
	for _, locale := range page.Languages {
		raw, err := os.ReadFile(filepath.Join("..", "..", "messages", locale+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var messages map[string]string
		if err := json.Unmarshal(raw, &messages); err != nil {
			t.Fatal(err)
		}
		delete(messages, "$schema")
		files[locale] = messages
	}
	return files
}

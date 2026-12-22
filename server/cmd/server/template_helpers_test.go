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
func testSite(t testing.TB) *Site {
	t.Helper()
	origin := publicorigin.FromEnv()
	read, ok := readTestSites.Load(origin)
	if !ok {
		_, here, _, _ := runtime.Caller(0) // some tests change the working directory
		site, err := loadSite(siteSettings{
			files: os.DirFS(filepath.Join(filepath.Dir(here), "..", "..")), assets: "../web/dist", publicOrigin: origin,
		}, areaTemplateFuncs()...)
		if err != nil {
			t.Fatal(err)
		}
		read, _ = readTestSites.LoadOrStore(origin, site)
	}
	site := *read.(*Site)
	return &site
}

// siteOf draws templates made up by a test, with keys for messages.
func siteOf(templates string) *Site {
	return siteWith(siteSettings{publicOrigin: publicorigin.FromEnv()}, templates)
}

func siteWith(settings siteSettings, templates string) *Site {
	files := fstest.MapFS{}
	for name, content := range map[string]string{
		"messages/en.json": "{}", "messages/it.json": "{}",
		"templates/made-up.html": templates, "templates/pages/none.html": "", "templates/components/none.html": "",
	} {
		files[name] = &fstest.MapFile{Data: []byte(content)}
	}
	settings.files = files
	site, err := loadSite(settings)
	if err != nil {
		panic(err)
	}
	return site
}

// inLanguage is the request of a visitor who chose locale.
func inLanguage(locale string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: localeCookie, Value: locale})
	return r
}

// siteMessages are the messages of a site in one language.
type siteMessages struct {
	site   *Site
	locale string
}

func (m siteMessages) T(key string, args ...any) string {
	return m.site.Text(inLanguage(m.locale), key, args...)
}

func (m siteMessages) Message(message Message) string {
	if message.Key == "" {
		return message.Text
	}
	return m.T(message.Key, message.Args...)
}

// siteTemplates draws one template by itself, in one language.
type siteTemplates struct {
	site   *Site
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
	return loadTestCatalogs(t)[defaultLocale].T(key, args...)
}

func parseTestTemplates(t testing.TB) siteTemplates {
	t.Helper()
	return siteTemplates{testSite(t), defaultLocale}
}

func parseTestLocaleTemplates(t testing.TB) (map[string]siteTemplates, map[string]siteMessages) {
	t.Helper()
	site := testSite(t)
	templates, messages := map[string]siteTemplates{}, map[string]siteMessages{}
	for _, locale := range supportedLocales {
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
	for _, locale := range supportedLocales {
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

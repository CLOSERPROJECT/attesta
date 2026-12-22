package main

import (
	"html"
	"html/template"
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

var readTestSite = sync.OnceValues(func() (*Site, error) {
	_, here, _, _ := runtime.Caller(0) // some tests change the working directory
	return loadSite(siteSettings{files: os.DirFS(filepath.Join(filepath.Dir(here), "..", "..")), assets: "../web/dist"}, areaTemplateFuncs()...)
})

// testSite draws the real pages. Every call gives another one, so a test may change it.
func testSite(t testing.TB) *Site {
	t.Helper()
	read, err := readTestSite()
	if err != nil {
		t.Fatal(err)
	}
	site := *read
	site.settings.publicOrigin = publicorigin.FromEnv()
	return &site
}

// siteOf draws templates made up by a test, with keys for messages.
func siteOf(templates string) *Site {
	files := fstest.MapFS{}
	for name, content := range map[string]string{
		"messages/en.json": "{}", "messages/it.json": "{}",
		"templates/made-up.html": templates, "templates/pages/none.html": "", "templates/components/none.html": "",
	} {
		files[name] = &fstest.MapFile{Data: []byte(content)}
	}
	site, err := loadSite(siteSettings{files: files, publicOrigin: publicorigin.FromEnv()})
	if err != nil {
		panic(err)
	}
	return site
}

func loadTestCatalogs(t testing.TB) Catalogs {
	t.Helper()
	return testSite(t).catalogs
}

func testCatalogT(t testing.TB, key string, args ...any) string {
	t.Helper()
	return loadTestCatalogs(t)[defaultLocale].T(key, args...)
}

func parseTestTemplates(t testing.TB) *template.Template {
	t.Helper()
	return testSite(t).templates[defaultLocale]
}

func parseTestLocaleTemplates(t testing.TB) (map[string]*template.Template, Catalogs) {
	t.Helper()
	site := testSite(t)
	return site.templates, site.catalogs
}

func testCatalogInHTML(t testing.TB, key string) string {
	t.Helper()
	return html.EscapeString(testCatalogT(t, key))
}

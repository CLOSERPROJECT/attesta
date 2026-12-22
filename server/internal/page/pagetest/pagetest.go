// Package pagetest gives tests of an area a site to draw its pages with.
package pagetest

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/publicorigin"
)

// Folder is where the server keeps its templates and messages. Tests run elsewhere.
func Folder() string {
	_, here, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(here), "..", "..", "..")
}

// Reading all templates takes too long to do it in every test.
var sites sync.Map

// Site draws the real pages. Every call gives another one, so a test may greet with it.
//
// Reading the templates needs the functions of all areas. Those that the test does not
// bring are stood in for, and drawing a template that calls one of them fails.
//
// Scripts and styles come from ../web/dist of the working folder, as in the program: there
// are none, unless the test makes some.
func Site(t testing.TB, areas ...template.FuncMap) *page.Site {
	t.Helper()
	funcs := template.FuncMap{}
	for _, area := range areas {
		maps.Copy(funcs, area)
	}
	origin := publicorigin.FromEnv()
	key := fmt.Sprint(origin, slices.Sorted(maps.Keys(funcs)))
	site, ok := sites.Load(key)
	if !ok {
		read, err := load(page.Settings{Files: os.DirFS(Folder()), Assets: "../web/dist", PublicOrigin: origin}, funcs)
		if err != nil {
			t.Fatal(err)
		}
		site, _ = sites.LoadOrStore(key, read)
	}
	another := *site.(*page.Site)
	return &another
}

var notDefined = regexp.MustCompile(`function "(\w+)" not defined`)

func load(settings page.Settings, funcs template.FuncMap) (*page.Site, error) {
	for {
		site, err := page.Load(settings, funcs)
		missing := notDefined.FindStringSubmatch(fmt.Sprint(err))
		if missing == nil {
			return site, err
		}
		funcs[missing[1]] = func(...any) (string, error) {
			return "", fmt.Errorf("%s belongs to an area that this test did not bring", missing[1])
		}
	}
}

// SiteOf draws templates that a test makes up. Its messages are their keys.
func SiteOf(templates string) *page.Site {
	site, err := page.Load(page.Settings{Files: made(templates), PublicOrigin: publicorigin.FromEnv()})
	if err != nil {
		panic(err)
	}
	return site
}

func made(templates string) fstest.MapFS {
	return fstest.MapFS{
		"messages/en.json": {Data: []byte("{}")}, "messages/it.json": {Data: []byte("{}")},
		"templates/made-up.html": {Data: []byte(templates)}, "templates/pages/none.html": {}, "templates/components/none.html": {},
	}
}

// Visitor looks at a site in one language.
type Visitor struct {
	Site     *page.Site
	Language string
}

func (v Visitor) request() *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: "PARAGLIDE_LOCALE", Value: v.Language})
	return r
}

// ExecuteTemplate draws one template by itself.
func (v Visitor) ExecuteTemplate(w io.Writer, name string, data any) error {
	rec := httptest.NewRecorder()
	if err := v.Site.Render(rec, v.request(), name, data); err != nil {
		return err
	}
	_, err := io.Copy(w, rec.Body)
	return err
}

func (v Visitor) T(key string, args ...any) string {
	return v.Site.Text(v.request(), key, args...)
}

func (v Visitor) Message(m page.Message) string {
	if m.Key == "" {
		return m.Text
	}
	return v.T(m.Key, m.Args...)
}

// Messages are the messages as they are written, by language and key.
func Messages(t testing.TB) map[string]map[string]string {
	t.Helper()
	files := map[string]map[string]string{}
	for _, language := range page.Languages {
		raw, err := os.ReadFile(filepath.Join(Folder(), "messages", language+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var messages map[string]string
		if err := json.Unmarshal(raw, &messages); err != nil {
			t.Fatal(err)
		}
		delete(messages, "$schema")
		files[language] = messages
	}
	return files
}

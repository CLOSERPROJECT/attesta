package main

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

// testSite stands in for functions that no area brings, so it cannot find this out.
func TestAreasBringEveryTemplateFunction(t *testing.T) {
	if _, err := page.Load(page.Settings{Files: os.DirFS(pagetest.Folder())}, areaTemplateFuncs()...); err != nil {
		t.Fatal(err)
	}
}

func TestSiteHasThePageTemplates(t *testing.T) {
	templates := loadTestCatalogs(t)
	missing := func(err error) bool { return err != nil && strings.Contains(err.Error(), "is undefined") }
	for locale, tmpl := range templates {
		if !missing(tmpl.ExecuteTemplate(io.Discard, "no_such_template", nil)) {
			t.Errorf("%s: nothing says that a template is missing", locale)
		}
		for _, name := range []string{"layout.html", "breadcrumbs", "home_body", "process_body", "stream.html"} {
			if missing(tmpl.ExecuteTemplate(io.Discard, name, nil)) {
				t.Errorf("%s: missing template %q", locale, name)
			}
		}
	}
}

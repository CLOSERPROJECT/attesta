package main

import (
	"io"
	"strings"
	"testing"
)

func TestSiteHasThePageTemplates(t *testing.T) {
	templates, _ := parseTestLocaleTemplates(t)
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

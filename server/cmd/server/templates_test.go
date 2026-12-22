package main

import (
	"html/template"
	"testing"
	"testing/fstest"
)

func TestSiteHasThePageTemplates(t *testing.T) {
	for locale, tmpl := range testSite(t).templates {
		for _, name := range []string{"layout.html", "breadcrumbs", "home_body", "process_body", "stream.html"} {
			if tmpl.Lookup(name) == nil {
				t.Errorf("%s: missing template %q", locale, name)
			}
		}
	}
}

func TestLoadSiteErrors(t *testing.T) {
	broken := func(name, content string) fstest.MapFS {
		files := fstest.MapFS{}
		for _, file := range []string{"messages/en.json", "messages/it.json"} {
			files[file] = &fstest.MapFile{Data: []byte("{}")}
		}
		for _, file := range []string{"templates/a.html", "templates/pages/b.html", "templates/components/c.html"} {
			files[file] = &fstest.MapFile{}
		}
		files[name] = &fstest.MapFile{Data: []byte(content)}
		return files
	}
	for _, tc := range []struct{ why, file, content string }{
		{"messages", "messages/it.json", "{"},
		{"template", "templates/a.html", "{{"},
		{"function of an area that brought none", "templates/a.html", "{{ ofAnArea }}"},
	} {
		if _, err := loadSite(siteSettings{files: broken(tc.file, tc.content)}); err == nil {
			t.Errorf("%s: no error", tc.why)
		}
	}
	ofAnArea := template.FuncMap{"ofAnArea": func() string { return "" }}
	if _, err := loadSite(siteSettings{files: broken("templates/a.html", "{{ ofAnArea }}")}, ofAnArea); err != nil {
		t.Errorf("with the function of the area: %v", err)
	}
}

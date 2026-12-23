package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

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

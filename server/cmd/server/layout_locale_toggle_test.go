package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestLayoutShowsLocaleToggleBeforeThemeToggle(t *testing.T) {
	byLocale := parseTestLocaleTemplates(t)

	for _, tc := range []struct {
		locale, label string
	}{
		{"it", "EN"},
		{"en", "IT"},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			var rendered bytes.Buffer
			if err := byLocale[tc.locale].ExecuteTemplate(&rendered, "layout.html", PageBase{}); err != nil {
				t.Fatalf("ExecuteTemplate() error = %v", err)
			}
			body := rendered.String()

			if !strings.Contains(body, `id="locale-toggle"`) {
				t.Fatalf("expected locale toggle in layout, got:\n%s", body)
			}
			if !strings.Contains(body, `id="theme-toggle"`) {
				t.Fatalf("expected theme toggle in layout, got:\n%s", body)
			}
			localeIdx := strings.Index(body, `id="locale-toggle"`)
			themeIdx := strings.Index(body, `id="theme-toggle"`)
			if localeIdx < 0 || themeIdx < 0 || localeIdx > themeIdx {
				t.Fatalf("expected locale toggle immediately before theme toggle, got:\n%s", body)
			}
			localeEnd := strings.Index(body[localeIdx:], `id="theme-toggle"`)
			if localeEnd < 0 {
				t.Fatalf("expected theme toggle after locale toggle, got:\n%s", body)
			}
			localeBlock := body[localeIdx : localeIdx+localeEnd]
			if !strings.Contains(localeBlock, tc.label) {
				t.Fatalf("expected visible label %q in locale toggle, got:\n%s", tc.label, localeBlock)
			}
		})
	}
}
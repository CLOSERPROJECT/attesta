package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestLayoutShowsLocaleMenuBeforeThemeToggle(t *testing.T) {
	byLocale := parseTestLocaleTemplates(t)

	for _, tc := range []struct {
		locale, triggerLabel string
	}{
		{"it", "IT"},
		{"en", "EN"},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			var rendered bytes.Buffer
			if err := byLocale[tc.locale].ExecuteTemplate(&rendered, "layout.html", PageBase{}); err != nil {
				t.Fatalf("ExecuteTemplate() error = %v", err)
			}
			body := rendered.String()

			if !strings.Contains(body, `id="locale-menu"`) {
				t.Fatalf("expected locale menu in layout, got:\n%s", body)
			}
			if !strings.Contains(body, `id="theme-toggle"`) {
				t.Fatalf("expected theme toggle in layout, got:\n%s", body)
			}
			localeIdx := strings.Index(body, `id="locale-menu"`)
			themeIdx := strings.Index(body, `id="theme-toggle"`)
			if localeIdx < 0 || themeIdx < 0 || localeIdx > themeIdx {
				t.Fatalf("expected locale menu immediately before theme toggle, got:\n%s", body)
			}
			localeEnd := strings.Index(body[localeIdx:], `id="theme-toggle"`)
			if localeEnd < 0 {
				t.Fatalf("expected theme toggle after locale menu, got:\n%s", body)
			}
			localeBlock := body[localeIdx : localeIdx+localeEnd]
			if !strings.Contains(localeBlock, tc.triggerLabel) {
				t.Fatalf("expected trigger label %q in locale menu, got:\n%s", tc.triggerLabel, localeBlock)
			}
			for _, want := range []string{
				`icon-flag-it`,
				`icon-flag-en`,
				`data-locale="it"`,
				`data-locale="en"`,
			} {
				if !strings.Contains(localeBlock, want) {
					t.Fatalf("expected locale option %q in menu, got:\n%s", want, localeBlock)
				}
			}
			currentAttr := `data-locale="` + tc.locale + `"`
			currentIdx := strings.Index(localeBlock, currentAttr)
			if currentIdx < 0 {
				t.Fatalf("expected current locale option %q in menu, got:\n%s", currentAttr, localeBlock)
			}
			currentEnd := strings.Index(localeBlock[currentIdx:], ">")
			if currentEnd < 0 {
				t.Fatalf("expected closing tag for current locale option, got:\n%s", localeBlock)
			}
			currentOption := localeBlock[currentIdx : currentIdx+currentEnd]
			if !strings.Contains(currentOption, `aria-current="true"`) || !strings.Contains(currentOption, "disabled") {
				t.Fatalf("expected current locale option to be selected, got:\n%s", currentOption)
			}
		})
	}
}
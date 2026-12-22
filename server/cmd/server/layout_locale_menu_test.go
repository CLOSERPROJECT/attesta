package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestLayoutShowsLocaleMenuBeforeThemeToggle(t *testing.T) {
	byLocale, _ := parseTestLocaleTemplates(t)

	for _, tc := range []struct {
		locale, triggerLabel string
	}{
		{"it", "IT"},
		{"en", "EN"},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			var rendered bytes.Buffer
			if err := byLocale[tc.locale].ExecuteTemplate(&rendered, "layout.html", page.Base{LocaleNext: "/my"}); err != nil {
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
			other := "en"
			if tc.locale == "en" {
				other = "it"
			}
			for _, want := range []string{
				`icon-flag-it`,
				`icon-flag-en`,
				`/locale?lang=` + other + `&amp;next=%2Fmy`,
			} {
				if !strings.Contains(localeBlock, want) {
					t.Fatalf("expected locale option %q in menu, got:\n%s", want, localeBlock)
				}
			}
			if strings.Contains(localeBlock, `data-locale`) {
				t.Fatalf("expected no data-locale attributes, got:\n%s", localeBlock)
			}
			currentIdx := strings.Index(localeBlock, `aria-current="true"`)
			if currentIdx < 0 {
				t.Fatalf("expected current locale marked with aria-current, got:\n%s", localeBlock)
			}
			currentStart := strings.LastIndex(localeBlock[:currentIdx], "<button")
			if currentStart < 0 {
				t.Fatalf("expected current locale as disabled button, got:\n%s", localeBlock)
			}
			currentEnd := strings.Index(localeBlock[currentStart:], "</button>")
			if currentEnd < 0 {
				t.Fatalf("expected closing button for current locale, got:\n%s", localeBlock)
			}
			currentOption := localeBlock[currentStart : currentStart+currentEnd]
			if !strings.Contains(currentOption, "disabled") {
				t.Fatalf("expected current locale button disabled, got:\n%s", currentOption)
			}
		})
	}
}

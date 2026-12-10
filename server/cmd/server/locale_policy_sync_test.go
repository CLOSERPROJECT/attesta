package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const paraglideLocaleCookie = "PARAGLIDE_LOCALE"

type inlangProjectSettings struct {
	Locales    []string `json:"locales"`
	BaseLocale string   `json:"baseLocale"`
}

func inlangSettingsPath(t *testing.T) string {
	t.Helper()
	return filepath.Join("..", "..", "..", "app", "project.inlang", "settings.json")
}

func loadInlangProjectSettings(t *testing.T) inlangProjectSettings {
	t.Helper()
	path := inlangSettingsPath(t)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var settings inlangProjectSettings
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return settings
}

func localeSet(codes []string) map[string]struct{} {
	set := make(map[string]struct{}, len(codes))
	for _, code := range codes {
		set[code] = struct{}{}
	}
	return set
}

func sortedLocaleKeys(set map[string]struct{}) []string {
	keys := make([]string, 0, len(set))
	for code := range set {
		keys = append(keys, code)
	}
	sort.Strings(keys)
	return keys
}

func TestLocalePolicyMatchesAppInlangSettings(t *testing.T) {
	settings := loadInlangProjectSettings(t)

	if localeCookie != paraglideLocaleCookie {
		t.Errorf("localeCookie = %q, want %q (Paraglide shared contract)", localeCookie, paraglideLocaleCookie)
	}

	if settings.BaseLocale != defaultLocale {
		t.Errorf("inlang baseLocale = %q, Go defaultLocale = %q", settings.BaseLocale, defaultLocale)
	}

	inlang := localeSet(settings.Locales)
	goLocales := localeSet(supportedLocales)

	var onlyInlang, onlyGo []string
	for code := range inlang {
		if _, ok := goLocales[code]; !ok {
			onlyInlang = append(onlyInlang, code)
		}
	}
	for code := range goLocales {
		if _, ok := inlang[code]; !ok {
			onlyGo = append(onlyGo, code)
		}
	}
	sort.Strings(onlyInlang)
	sort.Strings(onlyGo)

	if len(onlyInlang) > 0 || len(onlyGo) > 0 {
		var b strings.Builder
		b.WriteString("supported locale sets differ:\n")
		b.WriteString("  inlang settings.json locales: ")
		b.WriteString(strings.Join(sortedLocaleKeys(inlang), ", "))
		b.WriteString("\n  Go supportedLocales: ")
		b.WriteString(strings.Join(supportedLocales, ", "))
		if len(onlyInlang) > 0 {
			b.WriteString("\n  only in inlang: ")
			b.WriteString(strings.Join(onlyInlang, ", "))
		}
		if len(onlyGo) > 0 {
			b.WriteString("\n  only in Go: ")
			b.WriteString(strings.Join(onlyGo, ", "))
		}
		t.Error(b.String())
	}
}
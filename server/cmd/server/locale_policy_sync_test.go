package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Paraglide's defaults, which apply while app/vite.config.ts overrides neither.
const (
	paraglideDefaultCookieName   = "PARAGLIDE_LOCALE"
	paraglideDefaultCookieMaxAge = 60 * 60 * 24 * 400
)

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
func TestLocaleCookieMatchesAppParaglideConfig(t *testing.T) {
	path := filepath.Join("..", "..", "..", "app", "vite.config.ts")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	wantName := paraglideDefaultCookieName
	if m := regexp.MustCompile(`cookieName:\s*['"]([^'"]+)['"]`).FindSubmatch(raw); m != nil {
		wantName = string(m[1])
	}
	if localeCookie != wantName {
		t.Errorf("localeCookie = %q, /app Paraglide cookie = %q", localeCookie, wantName)
	}
	wantMaxAge := paraglideDefaultCookieMaxAge
	if m := regexp.MustCompile(`cookieMaxAge:\s*([0-9_]+)`).FindSubmatch(raw); m != nil {
		n, err := strconv.Atoi(strings.ReplaceAll(string(m[1]), "_", ""))
		if err != nil {
			t.Fatalf("parse cookieMaxAge %q: %v", m[1], err)
		}
		wantMaxAge = n
	}
	if localeCookieMaxAge != wantMaxAge {
		t.Errorf("localeCookieMaxAge = %d, /app Paraglide cookieMaxAge = %d", localeCookieMaxAge, wantMaxAge)
	}
}

// The server resolves cookie, then Accept-Language, then the base locale.
// /app must resolve in the same order or the two surfaces disagree for a
// visitor without the cookie.
func TestLocaleStrategyMatchesAppParaglideConfig(t *testing.T) {
	path := filepath.Join("..", "..", "..", "app", "vite.config.ts")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	m := regexp.MustCompile(`strategy:\s*\[([^\]]*)\]`).FindSubmatch(raw)
	if m == nil {
		t.Fatalf("%s sets no Paraglide strategy; the default ignores the browser language", path)
	}
	var got []string
	for _, s := range regexp.MustCompile(`['"]([^'"]+)['"]`).FindAllSubmatch(m[1], -1) {
		if name := string(s[1]); name != "globalVariable" {
			got = append(got, name)
		}
	}
	want := []string{"cookie", "preferredLanguage", "baseLocale"}
	if !slices.Equal(got, want) {
		t.Errorf("/app Paraglide strategy (without globalVariable) = %v, want %v", got, want)
	}
}

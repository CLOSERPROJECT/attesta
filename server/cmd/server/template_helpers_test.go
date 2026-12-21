package main

import (
	"html"
	"html/template"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Formatter-tolerant HTML match: collapse runs of whitespace and trim space
// next to tag boundaries so djLint wrapping does not break substring checks.
var (
	htmlSpaceAfterOpen   = regexp.MustCompile(`>\s+`)
	htmlSpaceBeforeClose = regexp.MustCompile(`\s+<`)
)

func compactHTML(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = htmlSpaceAfterOpen.ReplaceAllString(s, ">")
	s = htmlSpaceBeforeClose.ReplaceAllString(s, "<")
	return s
}

func assertContainsHTML(t testing.TB, body, want string) {
	t.Helper()
	if !strings.Contains(compactHTML(body), compactHTML(want)) {
		t.Fatalf("expected %q in HTML (whitespace-insensitive), got:\n%s", want, body)
	}
}

func loadTestCatalogs(t testing.TB) Catalogs {
	t.Helper()
	cats, err := loadCatalogs(filepath.Join("..", "..", messagesDir))
	if err != nil {
		t.Fatalf("load catalogs: %v", err)
	}
	return cats
}

func testCatalogT(t testing.TB, key string, args ...any) string {
	t.Helper()
	return loadTestCatalogs(t)[defaultLocale].T(key, args...)
}

// parseTestLocaleTemplates returns the per-locale sets the way main wires them.
func parseTestLocaleTemplates(t testing.TB) (map[string]*template.Template, Catalogs) {
	t.Helper()
	cats := loadTestCatalogs(t)
	byLocale, err := localizeTemplates(parseTestTemplatesWith(t, cats), cats)
	if err != nil {
		t.Fatalf("localize templates: %v", err)
	}
	return byLocale, cats
}

func parseTestTemplates(t testing.TB) *template.Template {
	t.Helper()
	return parseTestTemplatesWith(t, loadTestCatalogs(t))
}

func testCatalogInHTML(t testing.TB, key string) string {
	t.Helper()
	return html.EscapeString(testCatalogT(t, key))
}

func parseTestTemplatesWith(t testing.TB, cats Catalogs) *template.Template {
	t.Helper()
	tmpl := bindLocale(template.New("").Funcs(templateFuncs()), cats, defaultLocale)
	for _, pattern := range templateGlobPatterns {
		fullPattern := filepath.Join("..", "..", pattern)
		var err error
		tmpl, err = tmpl.ParseGlob(fullPattern)
		if err != nil {
			t.Fatalf("parse templates %s: %v", fullPattern, err)
		}
	}
	return tmpl
}

func testHomeFilterOptions(items ...StreamInstanceCard) []ProcessStatusGroup {
	return buildHomeFilterOptions(items)
}

func testHomeActiveProcessGroups(items []StreamInstanceCard, statusFilter, sortKey string, page int) []ProcessStatusGroup {
	if sortKey == "" {
		sortKey = "time_desc"
	}
	if statusFilter == "" {
		statusFilter = "all"
	}
	return []ProcessStatusGroup{buildHomeActiveProcessGroup("/my/streams/workflow", items, statusFilter, sortKey, page)}
}

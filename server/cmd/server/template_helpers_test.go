package main

import (
	"html"
	"html/template"
	"path/filepath"
	"testing"
)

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

func testTimelineStatusLabel(t testing.TB, status string) string {
	t.Helper()
	return loadTestCatalogs(t)[defaultLocale].StreamTimelineStatus(status)
}

func testFilterStatusLabel(t testing.TB, status string) string {
	t.Helper()
	return loadTestCatalogs(t)[defaultLocale].StreamFilterStatus(status)
}

func testTimelineStatusAria(t testing.TB, status string) string {
	t.Helper()
	cat := loadTestCatalogs(t)[defaultLocale]
	return cat.T("stream_chrome_status_aria", "status", cat.StreamTimelineStatus(status))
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

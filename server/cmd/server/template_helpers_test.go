package main

import (
	"html"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

const (
	defaultLocale = "en"
	localeCookie  = "PARAGLIDE_LOCALE"
)

func testSite(t testing.TB) *page.Site {
	t.Helper()
	return pagetest.Site(t, areaTemplateFuncs()...)
}

func parseTestTemplates(t testing.TB) pagetest.Visitor {
	t.Helper()
	return loadTestCatalogs(t)[defaultLocale]
}

// loadTestCatalogs gives a visitor for each language.
func loadTestCatalogs(t testing.TB) map[string]pagetest.Visitor {
	t.Helper()
	visitors, site := map[string]pagetest.Visitor{}, testSite(t)
	for _, language := range page.Languages {
		visitors[language] = pagetest.Visitor{Site: site, Language: language}
	}
	return visitors
}

func testCatalogT(t testing.TB, key string, args ...any) string {
	t.Helper()
	return parseTestTemplates(t).T(key, args...)
}

func testCatalogInHTML(t testing.TB, key string) string {
	t.Helper()
	return html.EscapeString(testCatalogT(t, key))
}

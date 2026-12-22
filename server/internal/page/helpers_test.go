package page_test

import (
	"testing"
	"testing/fstest"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func visitors(t testing.TB) map[string]pagetest.Visitor {
	t.Helper()
	visitors, site := map[string]pagetest.Visitor{}, pagetest.Site(t)
	for _, language := range page.Languages {
		visitors[language] = pagetest.Visitor{Site: site, Language: language}
	}
	return visitors
}

func english(t testing.TB) pagetest.Visitor {
	t.Helper()
	return visitors(t)["en"]
}

// folder holds the least that a site needs, with files on top. Every language has messages.
func folder(messages string, files map[string]string) fstest.MapFS {
	all := fstest.MapFS{}
	for name, content := range map[string]string{
		"messages/en.json": messages, "messages/it.json": messages,
		"templates/none.html": "", "templates/pages/none.html": "", "templates/components/none.html": "",
	} {
		all[name] = &fstest.MapFile{Data: []byte(content)}
	}
	for name, content := range files {
		all[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return all
}

func siteWith(t testing.TB, messages string, files map[string]string) *page.Site {
	t.Helper()
	site, err := page.Load(page.Settings{Files: folder(messages, files)})
	if err != nil {
		t.Fatal(err)
	}
	return site
}

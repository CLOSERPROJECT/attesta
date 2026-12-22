package pagetest

import (
	"context"
	"html/template"
	"io"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

type nobody struct{}

func (nobody) AccountMenu(identity.User) page.AccountMenu { return page.AccountMenu{} }

func (nobody) Attention(context.Context, identity.User) (page.Attention, error) {
	return page.Attention{HasAttention: true}, nil
}

func (nobody) HasWork(context.Context, identity.User) (bool, error) { return false, nil }

func TestSiteDrawsTheRealPages(t *testing.T) {
	site := Site(t)
	for language, messages := range Messages(t) {
		visitor := Visitor{Site: site, Language: language}
		var out strings.Builder
		if err := visitor.ExecuteTemplate(&out, "layout.html", page.Base{}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), `<html lang="`+language+`"`) {
			t.Errorf("%s: another language", language)
		}
		want := messages["chrome_dashboard"]
		if want == "" || visitor.T("chrome_dashboard") != want || visitor.Message(page.Say("chrome_dashboard")) != want || visitor.Message(page.Literal("x")) != "x" {
			t.Errorf("%s: chrome_dashboard = %q, want %q", language, visitor.T("chrome_dashboard"), want)
		}
	}
	site.Greet(nobody{}, nobody{})
	if Site(t).BaseFor(Visitor{}.request(), identity.User{}, "").HasAttention {
		t.Error("the greeting of one test shows in another")
	}
}

func TestOnlyTemplatesOfAreasLeftOutFail(t *testing.T) {
	draw := func(site *page.Site, name string) error {
		return Visitor{Site: site, Language: "en"}.ExecuteTemplate(io.Discard, name, nil)
	}
	madeUp := SiteOf(`{{ define "mine" }}ok{{ end }}`)
	if err := draw(madeUp, "mine"); err != nil {
		t.Error(err)
	}
	if err := draw(madeUp, "theirs"); err == nil {
		t.Error("a template that is not there was drawn")
	}
	site, err := load(page.Settings{Files: made(`{{ define "mine" }}{{ mine }}{{ end }}{{ define "theirs" }}{{ theirs }}{{ end }}`)}, template.FuncMap{"mine": func() string { return "" }})
	if err != nil {
		t.Fatal(err)
	}
	if err := draw(site, "mine"); err != nil {
		t.Error(err)
	}
	if err := draw(site, "theirs"); err == nil || !strings.Contains(err.Error(), "theirs belongs to an area") {
		t.Errorf("error = %v", err)
	}
}

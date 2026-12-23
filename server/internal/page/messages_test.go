package page_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template/parse"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func TestCatalogsHaveSameKeysAndNoEmptyValues(t *testing.T) {
	cats := pagetest.Messages(t)
	for _, locale := range page.Languages {
		for key, val := range cats[locale] {
			if strings.TrimSpace(val) == "" {
				t.Errorf("%s: key %q is empty", locale, key)
			}
			for _, other := range page.Languages {
				if _, ok := cats[other][key]; !ok {
					t.Errorf("key %q in %s but missing in %s", key, locale, other)
				}
			}
		}
	}
}

func TestTemplateTranslationKeysExistInEveryCatalog(t *testing.T) {
	cats := pagetest.Messages(t)

	seen := map[string]bool{}
	for _, tree := range templateTrees(t) {
		for _, key := range translationKeys(tree.Root) {
			seen[key] = true
		}
	}
	if len(seen) == 0 {
		t.Fatal("found no t calls; the walker is probably broken")
	}
	for key := range seen {
		for _, locale := range page.Languages {
			if _, ok := cats[locale][key]; !ok {
				t.Errorf("template uses t %q but %s catalog lacks it", key, locale)
			}
		}
	}
}

func templateTrees(t *testing.T) map[string]*parse.Tree {
	t.Helper()
	trees := map[string]*parse.Tree{}
	err := filepath.WalkDir(filepath.Join(pagetest.Folder(), "templates"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".html" {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		tree := parse.New(entry.Name())
		tree.Mode = parse.SkipFuncCheck
		_, err = tree.Parse(string(raw), "", "", trees)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return trees
}

func translationKeys(node parse.Node) []string {
	var keys []string
	var walkNode func(parse.Node)
	walkList := func(l *parse.ListNode) {
		if l != nil {
			walkNode(l)
		}
	}
	walkPipe := func(p *parse.PipeNode) {
		if p != nil {
			walkNode(p)
		}
	}
	walkNode = func(n parse.Node) {
		switch n := n.(type) {
		case *parse.ListNode:
			for _, child := range n.Nodes {
				walkNode(child)
			}
		case *parse.ActionNode:
			walkPipe(n.Pipe)
		case *parse.IfNode:
			walkPipe(n.Pipe)
			walkList(n.List)
			walkList(n.ElseList)
		case *parse.RangeNode:
			walkPipe(n.Pipe)
			walkList(n.List)
			walkList(n.ElseList)
		case *parse.WithNode:
			walkPipe(n.Pipe)
			walkList(n.List)
			walkList(n.ElseList)
		case *parse.TemplateNode:
			walkPipe(n.Pipe)
		case *parse.PipeNode:
			for _, cmd := range n.Cmds {
				walkNode(cmd)
			}
		case *parse.CommandNode:
			if len(n.Args) >= 2 {
				if id, ok := n.Args[0].(*parse.IdentifierNode); ok && id.Ident == "t" {
					if s, ok := n.Args[1].(*parse.StringNode); ok {
						keys = append(keys, s.Text)
					}
				}
			}
			for _, arg := range n.Args {
				walkNode(arg)
			}
		}
	}
	walkNode(node)
	return keys
}

func TestTextFillsInTheMessage(t *testing.T) {
	site := siteWith(t, `{}`, map[string]string{"messages/en.json": `{"hello": "Hi {name}, {name}!"}`})
	if got := site.Text(nil, "hello", "name", "Ada"); got != "Hi Ada, Ada!" {
		t.Errorf("Text = %q", got)
	}
	if got := site.Text(nil, "nope"); got != "nope" {
		t.Errorf("missing message = %q, want its key", got)
	}
}

func TestMessageIsAKeyOrText(t *testing.T) {
	site := siteWith(t, `{"hello": "Ciao {name}"}`, map[string]string{"templates/a.html": `{{ define "one" }}{{ tm . }}{{ end }}`})
	for want, message := range map[string]page.Message{"Ciao Ada": page.Say("hello", "name", "Ada"), "hello": page.Literal("hello"), "": {}} {
		var out strings.Builder
		if err := (pagetest.Visitor{Site: site, Language: "it"}).ExecuteTemplate(&out, "one", message); err != nil {
			t.Fatal(err)
		}
		if out.String() != want || message.IsZero() != (want == "") {
			t.Errorf("%+v = %q, want %q", message, out.String(), want)
		}
	}
}

func TestShortDay(t *testing.T) {
	files := map[string]string{"templates/a.html": `{{ define "day" }}{{ shortDay . }}{{ end }}`}
	for _, language := range page.Languages {
		raw, err := os.ReadFile(filepath.Join(pagetest.Folder(), "messages", language+".json"))
		if err != nil {
			t.Fatal(err)
		}
		files["messages/"+language+".json"] = string(raw)
	}
	site := siteWith(t, `{}`, files)
	for _, tc := range []struct{ language, in, want string }{
		{"it", "2026-12-16", "16 dic"},
		{"en", "2026-12-16", "16 Dec"},
		{"it", "2026-01-05", "5 gen"},
		{"en", "2026-03-31", "31 Mar"},
		{"it", "not a day", "not a day"},
		{"it", "", ""},
	} {
		var out strings.Builder
		if err := (pagetest.Visitor{Site: site, Language: tc.language}).ExecuteTemplate(&out, "day", tc.in); err != nil {
			t.Fatal(err)
		}
		if out.String() != tc.want {
			t.Errorf("%s shortDay(%q) = %q, want %q", tc.language, tc.in, out.String(), tc.want)
		}
	}
}

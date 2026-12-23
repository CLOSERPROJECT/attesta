package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The row for /api/org/ takes every address below it, so one without a row of its own would
// work and stay out of the table. The handler cannot say which addresses it knows, so this
// reads its source.
func TestEveryAddressOfTheOrgAPIHasARow(t *testing.T) {
	handler := addressesInOrgAPI(t)
	table := map[string]bool{}
	for _, row := range (&testServer{site: testSite(t)}).routes() {
		path := strings.TrimSuffix(row.Path, "/{$}")
		if below, found := strings.CutPrefix(path, "/api/org/"); found && below != "" {
			beforeName, _, _ := strings.Cut(path, "{")
			table[beforeName] = true
		}
	}
	if got, want := slices.Sorted(maps.Keys(table)), slices.Sorted(maps.Keys(handler)); !slices.Equal(got, want) {
		t.Errorf("routes.go has rows for\n%q, but internal/org answers\n%q", got, want)
	}
}

// addressesInOrgAPI ends an address in "/" when the handler takes what is below it.
func addressesInOrgAPI(t *testing.T) map[string]bool {
	t.Helper()
	files, err := filepath.Glob("../../internal/org/*.go")
	if err != nil {
		t.Fatal(err)
	}
	texts := map[string]string{}
	var choice *ast.SwitchStmt
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, source, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ValueSpec:
				for i, value := range n.Values {
					if text, isText := value.(*ast.BasicLit); isText && text.Kind == token.STRING {
						texts[n.Names[i].Name], _ = strconv.Unquote(text.Value)
					}
				}
			case *ast.FuncDecl:
				if n.Name.Name == "ServeHTTP" && filepath.Base(name) == "http.go" {
					choice, _ = n.Body.List[len(n.Body.List)-1].(*ast.SwitchStmt)
				}
			}
			return true
		})
	}
	if choice == nil {
		t.Fatal("org.API no longer ends in a switch over its addresses: teach this test the new shape")
	}

	var text func(ast.Expr) string
	text = func(e ast.Expr) string {
		switch e := e.(type) {
		case *ast.BasicLit:
			s, _ := strconv.Unquote(e.Value)
			return s
		case *ast.Ident:
			return texts[e.Name]
		case *ast.BinaryExpr:
			return text(e.X) + text(e.Y)
		}
		return ""
	}
	found := map[string]bool{}
	for _, clause := range choice.Body.List {
		for _, condition := range clause.(*ast.CaseClause).List {
			address := ""
			switch c := condition.(type) {
			case *ast.BinaryExpr: // path == address
				if c.Op == token.EQL {
					address = text(c.Y)
				}
			case *ast.CallExpr: // strings.HasPrefix(path, address)
				if len(c.Args) == 2 {
					address = text(c.Args[1])
				}
			}
			if !strings.HasPrefix(address, "/api/org/") {
				t.Fatalf("a case of org.API that this test cannot read: %T %q", condition, address)
			}
			found[address] = true
		}
	}
	return found
}

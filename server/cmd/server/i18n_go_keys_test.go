package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestGoTranslationKeysExistInEveryCatalog(t *testing.T) {
	cats := messageFiles(t)
	keys := collectGoCatalogKeys(t)
	if len(keys) == 0 {
		t.Fatal("found no Go catalog keys; scanner may be broken")
	}
	for key := range keys {
		for _, locale := range page.Languages {
			if _, ok := cats[locale][key]; !ok {
				t.Errorf("Go uses catalog key %q but %s catalog lacks it", key, locale)
			}
		}
	}
}

// collectGoCatalogKeys walks non-test Go sources for catalog key literals in Text(),
// ErrorKey / Confirmation struct fields, and WithNotice(..., key).
func collectGoCatalogKeys(t *testing.T) map[string]struct{} {
	t.Helper()
	keys := make(map[string]struct{})
	fset := token.NewFileSet()
	for _, path := range goSources(t) {
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch node := n.(type) {
				case *ast.CallExpr:
					recordCallExprKeys(node, keys)
				case *ast.KeyValueExpr:
					recordStructKeyLiteral(node, keys)
				}
				return true
			})
		}
	}
	return keys
}

// A key can be spelled in any package, however deep, so the folders are walked, not listed.
func goSources(t *testing.T) []string {
	t.Helper()
	var paths []string
	for _, root := range []string{".", "../../internal"} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !entry.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
				paths = append(paths, path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return paths
}

func recordCallExprKeys(call *ast.CallExpr, keys map[string]struct{}) {
	name := callName(call.Fun)
	switch name {
	case "Text":
		if len(call.Args) < 2 {
			return
		}
		if lit, ok := call.Args[1].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			keys[unquoteGoString(lit.Value)] = struct{}{}
		}
	case "WithNotice":
		if len(call.Args) < 2 {
			return
		}
		if lit, ok := call.Args[1].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			keys[unquoteGoString(lit.Value)] = struct{}{}
		}
	}
}

func recordStructKeyLiteral(kv *ast.KeyValueExpr, keys map[string]struct{}) {
	id, ok := kv.Key.(*ast.Ident)
	if !ok {
		return
	}
	switch id.Name {
	case "ErrorKey", "Confirmation":
	default:
		return
	}
	if lit, ok := kv.Value.(*ast.BasicLit); ok && lit.Kind == token.STRING {
		keys[unquoteGoString(lit.Value)] = struct{}{}
	}
}

func callName(expr ast.Expr) string {
	switch fn := expr.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		return fn.Sel.Name
	}
	return ""
}

func unquoteGoString(raw string) string {
	if unquoted, err := strconv.Unquote(raw); err == nil {
		return unquoted
	}
	return strings.Trim(raw, `"`)
}

// Keys whose name is put together at run time, so no source file spells them.
var runtimeKeyPrefixes = []string{
	"chrome_locale_", "date_month_short_", "stream_history_range_", "stream_map_mark_", "stream_status_",
}

func TestEveryCatalogKeyIsUsed(t *testing.T) {
	var sources strings.Builder
	paths := goSources(t)
	for _, pattern := range []string{"../../templates/*.html", "../../templates/*/*.html", "../../../web/src/main.js"} {
		matches, err := filepath.Glob(pattern)
		if err != nil || len(matches) == 0 {
			t.Fatalf("no sources for %q: %v", pattern, err)
		}
		paths = append(paths, matches...)
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sources.Write(raw)
	}
	quoted := map[string]bool{}
	for _, m := range regexp.MustCompile("[\"'`]([a-zA-Z0-9_]+)[\"'`]").FindAllStringSubmatch(sources.String(), -1) {
		quoted[m[1]] = true
	}
	plural := regexp.MustCompile(`_(one|other|two|many)$`)
	for key := range messageFiles(t)[page.DefaultLocale] {
		runtime := slices.ContainsFunc(runtimeKeyPrefixes, func(p string) bool { return strings.HasPrefix(key, p) })
		if !runtime && !quoted[key] && !quoted[plural.ReplaceAllString(key, "")] {
			t.Errorf("catalog key %q is used nowhere", key)
		}
	}
}

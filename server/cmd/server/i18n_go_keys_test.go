package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestGoTranslationKeysExistInEveryCatalog(t *testing.T) {
	cats := loadTestCatalogs(t)
	keys := collectGoCatalogKeys(t)
	if len(keys) == 0 {
		t.Fatal("found no Go catalog keys; scanner may be broken")
	}
	for key := range keys {
		for _, locale := range supportedLocales {
			if _, ok := cats[locale][key]; !ok {
				t.Errorf("Go uses catalog key %q but %s catalog lacks it", key, locale)
			}
		}
	}
}

// collectGoCatalogKeys walks non-test Go sources for catalog key literals in msg(),
// ErrorKey / Confirmation struct fields, and pathWithNotice(..., key).
func collectGoCatalogKeys(t *testing.T) map[string]struct{} {
	t.Helper()
	keys := make(map[string]struct{})
	fset := token.NewFileSet()
	dir := "."
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".go") || strings.HasSuffix(ent.Name(), "_test.go") {
			continue
		}
		path := filepath.Join(dir, ent.Name())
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

func recordCallExprKeys(call *ast.CallExpr, keys map[string]struct{}) {
	name := callName(call.Fun)
	switch name {
	case "msg":
		if len(call.Args) < 2 {
			return
		}
		if lit, ok := call.Args[1].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			keys[unquoteGoString(lit.Value)] = struct{}{}
		}
	case "pathWithNotice":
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
	for _, pattern := range []string{"*.go", "../../internal/*/*.go", "../../templates/*.html", "../../templates/*/*.html", "../../../web/src/main.js"} {
		paths, err := filepath.Glob(pattern)
		if err != nil || len(paths) == 0 {
			t.Fatalf("no sources for %q: %v", pattern, err)
		}
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			sources.Write(raw)
		}
	}
	quoted := map[string]bool{}
	for _, m := range regexp.MustCompile("[\"'`]([a-zA-Z0-9_]+)[\"'`]").FindAllStringSubmatch(sources.String(), -1) {
		quoted[m[1]] = true
	}
	plural := regexp.MustCompile(`_(one|other|two|many)$`)
	for key := range loadTestCatalogs(t)[defaultLocale] {
		runtime := slices.ContainsFunc(runtimeKeyPrefixes, func(p string) bool { return strings.HasPrefix(key, p) })
		if !runtime && !quoted[key] && !quoted[plural.ReplaceAllString(key, "")] {
			t.Errorf("catalog key %q is used nowhere", key)
		}
	}
}

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var noticeKeyHelperFuncs = map[string]struct{}{
	"loginNoticeKey":         {},
	"verifyNoticeKey":        {},
	"resetNoticeKey":         {},
	"emailVerifiedNoticeKey": {},
}

// goCatalogKeyAllowlist holds dynamic keys the AST cannot see as string literals.
var goCatalogKeyAllowlist = map[string]struct{}{}

func TestGoTranslationKeysExistInEveryCatalog(t *testing.T) {
	cats := loadTestCatalogs(t)
	keys := collectGoCatalogKeys(t)
	if len(keys) == 0 {
		t.Fatal("found no Go catalog keys; scanner may be broken")
	}
	for key := range keys {
		if _, ok := goCatalogKeyAllowlist[key]; ok {
			continue
		}
		for _, locale := range supportedLocales {
			if _, ok := cats[locale][key]; !ok {
				t.Errorf("Go uses catalog key %q but %s catalog lacks it", key, locale)
			}
		}
	}
}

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
			_, trackReturns := noticeKeyHelperFuncs[fn.Name.Name]
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch node := n.(type) {
				case *ast.CallExpr:
					recordCallExprKeys(node, keys)
				case *ast.KeyValueExpr:
					recordErrorKeyLiteral(node, keys)
				case *ast.ReturnStmt:
					if trackReturns {
						recordStringReturn(node, keys)
					}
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
	case "msg", "noticeMessage":
		if len(call.Args) < 2 {
			return
		}
		if lit, ok := call.Args[1].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			keys[unquoteGoString(lit.Value)] = struct{}{}
		}
	}
}

func recordErrorKeyLiteral(kv *ast.KeyValueExpr, keys map[string]struct{}) {
	id, ok := kv.Key.(*ast.Ident)
	if !ok || id.Name != "ErrorKey" {
		return
	}
	if lit, ok := kv.Value.(*ast.BasicLit); ok && lit.Kind == token.STRING {
		keys[unquoteGoString(lit.Value)] = struct{}{}
	}
}

func recordStringReturn(ret *ast.ReturnStmt, keys map[string]struct{}) {
	if len(ret.Results) != 1 {
		return
	}
	lit, ok := ret.Results[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return
	}
	key := unquoteGoString(lit.Value)
	if key != "" {
		keys[key] = struct{}{}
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
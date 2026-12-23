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
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func TestGoTranslationKeysExistInEveryCatalog(t *testing.T) {
	cats := pagetest.Messages(t)
	keys := collectGoCatalogKeys(t)
	for _, spelled := range []string{"dpp_chrome_subtitle", "home_notice_email_verified", "chrome_dashboard", "login_error_invalid_credentials", "stream_stages_one", "stream_stages_other"} {
		if _, ok := keys[spelled]; !ok {
			t.Errorf("did not find %q; the scanner may be broken", spelled)
		}
	}
	for key := range keys {
		for _, locale := range page.Languages {
			if _, ok := cats[locale][key]; !ok {
				t.Errorf("Go uses catalog key %q but %s catalog lacks it", key, locale)
			}
		}
	}
}

// collectGoCatalogKeys finds the keys spelled in non-test Go sources: arguments of the
// functions in keyArguments, and the fields ErrorKey and Confirmation.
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

// The argument of each function of internal/page that takes a key.
var keyArguments = map[string]int{"Text": 1, "WithNotice": 1, "Say": 0, "Count": 0}

func recordCallExprKeys(call *ast.CallExpr, keys map[string]struct{}) {
	at, takesKey := keyArguments[callName(call.Fun)]
	if !takesKey || len(call.Args) <= at {
		return
	}
	lit, ok := call.Args[at].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return
	}
	key := unquoteGoString(lit.Value)
	if callName(call.Fun) == "Count" {
		keys[key+"_one"], keys[key+"_other"] = struct{}{}, struct{}{}
		return
	}
	keys[key] = struct{}{}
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
	for key := range pagetest.Messages(t)["en"] {
		runtime := slices.ContainsFunc(runtimeKeyPrefixes, func(p string) bool { return strings.HasPrefix(key, p) })
		if !runtime && !quoted[key] && !quoted[plural.ReplaceAllString(key, "")] {
			t.Errorf("catalog key %q is used nowhere", key)
		}
	}
}

var writeHeaderBeforeRender = regexp.MustCompile(`w\.WriteHeader\([^)]*\)\s*\n\s*(_ = |if err := )?\w+(\.\w+)*\.Render\(`)

func TestProductionHandlersUseRenderEntrypoint(t *testing.T) {
	for _, path := range goSources(t) {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		s := string(raw)
		if name := filepath.Base(path); strings.Contains(s, ".ExecuteTemplate(") && name != "site.go" && name != "templates.go" {
			t.Errorf("%s: only Site executes a template; use Site.Render", path)
		}
		if writeHeaderBeforeRender.MatchString(s) {
			t.Errorf("%s: w.WriteHeader before Render drops Vary and the locale cookie; use RenderStatus", path)
		}
	}
	if !writeHeaderBeforeRender.MatchString("w.WriteHeader(400)\n\t_ = s.site.Render(w, r, name, view)") {
		t.Error("the pattern does not find what it looks for")
	}
}

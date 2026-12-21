package org

import (
	"reflect"
	"strings"
	"testing"
)

func TestValidateTaskScope(t *testing.T) {
	t.Parallel()
	catalogs := map[string]any{
		"materials": []any{
			map[string]any{"key": "glass", "label": "Glass"},
			map[string]any{"key": "plastic", "label": "Plastic"},
		},
		"notAList": "x",
	}
	schema := func(required ...any) map[string]any {
		return map[string]any{
			"type":       "object",
			"required":   required,
			"properties": map[string]any{"numeroFir": map[string]any{"type": "string"}, "other": map[string]any{"type": "string"}},
		}
	}
	task := func(scope any, mutate func(TaskConfig)) TaskConfig {
		t := TaskConfig{
			"id":     "arrive",
			"submit": "many",
			"scope":  scope,
			"schema": schema("numeroFir"),
			"recap": map[string]any{
				"entity":  "lot",
				"columns": []any{map[string]any{"field": "netWeight"}},
			},
		}
		if mutate != nil {
			mutate(t)
		}
		return t
	}
	ok := map[string]any{"field": "numeroFir", "from": "materials"}
	cases := []struct {
		name    string
		task    TaskConfig
		wantErr string
	}{
		{name: "valid", task: task(ok, nil)},
		{name: "valid without recap", task: task(ok, func(t TaskConfig) { delete(t, "recap") })},
		{name: "rejected on once", task: task(ok, func(t TaskConfig) { delete(t, "submit") }), wantErr: "scope is not allowed when submit is once"},
		{name: "not an object", task: task("numeroFir", nil), wantErr: "scope must be an object"},
		{name: "unknown key", task: task(map[string]any{"field": "numeroFir", "from": "materials", "by": "x"}, nil), wantErr: `unknown key "by"`},
		{name: "field required", task: task(map[string]any{"from": "materials"}, nil), wantErr: "scope.field is required"},
		{name: "from required", task: task(map[string]any{"field": "numeroFir", "from": " "}, nil), wantErr: "scope.from is required"},
		{name: "unknown catalog", task: task(map[string]any{"field": "numeroFir", "from": "nope"}, nil), wantErr: `scope.from: catalog "nope" missing`},
		{name: "catalog not a list", task: task(map[string]any{"field": "numeroFir", "from": "notAList"}, nil), wantErr: "must be a list of objects"},
		{name: "field not in schema", task: task(map[string]any{"field": "ghost", "from": "materials"}, nil), wantErr: `scope.field "ghost" is not a property of schema`},
		{name: "field not required", task: task(ok, func(t TaskConfig) { t["schema"] = schema("other") }), wantErr: "must be listed in schema.required"},
		{name: "field not an entity fact", task: task(map[string]any{"field": "other", "from": "materials"}, func(t TaskConfig) { t["schema"] = schema("other") }), wantErr: `scope.field "other" not a fact of domain.entities.lot`},
		{name: "column duplicates scope field", task: task(ok, func(t TaskConfig) {
			t["recap"] = map[string]any{"entity": "lot", "columns": []any{map[string]any{"field": "numeroFir"}}}
		}), wantErr: `duplicates scope.field`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := recapBaseCfg(tc.task)
			cfg.Catalogs = catalogs
			err := ValidateRecapConfig(cfg)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidateRecapConfig: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err=%v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

var narrowCatalogs = map[string]any{
	"materials": []any{
		map[string]any{"key": "glass", "label": "Glass", "color": "cyan"},
		map[string]any{"key": "plastic", "label": "Plastic"},
		map[string]any{"key": "paper", "label": "Paper"},
	},
}

func narrowRows(keys ...string) []TaskRecapRow {
	rows := make([]TaskRecapRow, len(keys))
	for i, k := range keys {
		rows[i] = TaskRecapRow{Key: string(rune('a' + i)), scopeKey: k}
	}
	return rows
}

func TestTaskScopeNarrow(t *testing.T) {
	t.Parallel()
	scope := TaskScope{Field: "material", From: "materials"}
	rows := narrowRows("plastic", "glass", "zz", "plastic", "")

	t.Run("counts before filter and zero counts kept", func(t *testing.T) {
		got, kept := scope.narrow(rows, narrowCatalogs, "plastic")
		want := []TaskRecapScopeOption{
			{ScopeOption{Key: "glass", Label: "Glass", Palette: "cyan"}, 1},
			{ScopeOption{Key: "plastic", Label: "Plastic"}, 2},
			{ScopeOption{Key: "paper", Label: "Paper"}, 0},
		}
		if got.Field != "material" || !reflect.DeepEqual(got.Options, want) {
			t.Fatalf("scope = %#v", got)
		}
		if keys := rowKeys(kept); !reflect.DeepEqual(keys, []string{"a", "d"}) {
			t.Fatalf("kept = %v, want input order a, d", keys)
		}
	})

	t.Run("zero-count key stays active with no rows", func(t *testing.T) {
		got, kept := scope.narrow(rows, narrowCatalogs, "paper")
		if got.Active != "paper" || len(kept) != 0 {
			t.Fatalf("active=%q rows=%v", got.Active, rowKeys(kept))
		}
	})

	for name, requested := range map[string]string{"empty": "", "unknown": "nope"} {
		t.Run("active resolves to first for "+name, func(t *testing.T) {
			got, kept := scope.narrow(rows, narrowCatalogs, requested)
			if got.Active != "glass" || !reflect.DeepEqual(rowKeys(kept), []string{"b"}) {
				t.Fatalf("active=%q rows=%v", got.Active, rowKeys(kept))
			}
		})
	}

	t.Run("unresolvable catalog yields nil and rows unchanged", func(t *testing.T) {
		got, kept := TaskScope{Field: "material", From: "missing"}.narrow(rows, narrowCatalogs, "glass")
		if got != nil || !reflect.DeepEqual(kept, rows) {
			t.Fatalf("scope=%#v rows=%v", got, rowKeys(kept))
		}
	})
}

func TestTaskScopeOptionsFormScopeAndKeyOf(t *testing.T) {
	t.Parallel()
	scope := TaskScope{Field: "material", From: "materials"}
	options, err := scope.options(narrowCatalogs)
	if err != nil {
		t.Fatal(err)
	}
	want := []ScopeOption{{Key: "glass", Label: "Glass", Palette: "cyan"}, {Key: "plastic", Label: "Plastic"}, {Key: "paper", Label: "Paper"}}
	if !reflect.DeepEqual(options, want) {
		t.Fatalf("options = %#v", options)
	}
	form, err := scope.formScope(narrowCatalogs)
	if err != nil || form.Field != "material" || !reflect.DeepEqual(form.Options, want) {
		t.Fatalf("formScope = %#v, %v", form, err)
	}
	if _, err := (TaskScope{Field: "material", From: "nope"}).formScope(narrowCatalogs); err == nil {
		t.Fatal("formScope over a missing catalog must error")
	}
	for name, tc := range map[string]struct {
		facts map[string]any
		want  string
	}{
		"string":  {map[string]any{"material": "glass"}, "glass"},
		"missing": {map[string]any{}, ""},
		"nil":     {map[string]any{"material": nil}, ""},
		"number":  {map[string]any{"material": 7}, "7"},
	} {
		if got := scope.keyOf(tc.facts); got != tc.want {
			t.Fatalf("keyOf %s = %q, want %q", name, got, tc.want)
		}
	}
}

func TestKeyOfNilScope(t *testing.T) {
	var scope *TaskScope
	if got := scope.keyOf(map[string]any{"material": "glass"}); got != "" {
		t.Fatalf("nil scope keyOf = %q", got)
	}
}

func TestCatalogRowPalettes(t *testing.T) {
	catalogs := map[string]any{
		"mats": []any{
			map[string]any{"key": "glass", "color": "red"},
			map[string]any{"key": "bad", "color": "not-a-color"},
			map[string]any{"color": "red"},
			"junk",
		},
		"notlist": "x",
	}
	for name, tc := range map[string]struct {
		spec any
		want map[string]string
	}{
		"string spec":     {"mats", map[string]string{"glass": "red"}},
		"map spec":        {map[string]any{"from": "mats"}, map[string]string{"glass": "red"}},
		"missing catalog": {"nope", nil},
		"non-list":        {"notlist", nil},
		"empty name":      {"", nil},
		"other spec type": {7, nil},
	} {
		if got := catalogRowPalettes(tc.spec, catalogs); !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%s: got %#v, want %#v", name, got, tc.want)
		}
	}
}

func TestSchemaRequires(t *testing.T) {
	for name, tc := range map[string]struct {
		schema map[string]any
		want   bool
	}{
		"any slice":    {map[string]any{"required": []any{"a", "b"}}, true},
		"string slice": {map[string]any{"required": []string{"a", "b"}}, true},
		"absent":       {map[string]any{"required": []string{"c"}}, false},
		"no required":  {map[string]any{}, false},
	} {
		if got := schemaRequires(tc.schema, "b"); got != tc.want {
			t.Fatalf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}

func TestParseTaskScope(t *testing.T) {
	t.Parallel()
	if got, err := parseTaskScope(nil); got != nil || err != nil {
		t.Fatalf("nil task = %v, %v", got, err)
	}
	if got, err := parseTaskScope(TaskConfig{"id": "t"}); got != nil || err != nil {
		t.Fatalf("absent = %v, %v", got, err)
	}
	got, err := parseTaskScope(TaskConfig{"scope": map[string]any{"field": " material ", "from": "materials"}})
	if err != nil || got == nil || *got != (TaskScope{Field: "material", From: "materials"}) {
		t.Fatalf("parsed = %#v, %v", got, err)
	}
	if _, err := parseTaskScope(TaskConfig{"scope": "x"}); err == nil || !strings.Contains(err.Error(), "must be an object") {
		t.Fatalf("err = %v", err)
	}
}


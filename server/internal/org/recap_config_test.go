package org

import (
	"strings"
	"testing"
)

func recapBaseCfg(task TaskConfig) OrgConfig {
	cfg := validStreamCfg()
	cfg.Domain = DomainConfig{Entities: map[string]EntityKindSpec{
		"lot":   {Fields: []string{"numeroFir", "netWeight"}, Refs: map[string]string{"truckId": "truck"}},
		"truck": {Fields: []string{"truckWeight"}},
	}}
	intake := cfg.Jobs.Values["intake"].(Job)
	intake.Tasks = []TaskConfig{task}
	cfg.Jobs.Values["intake"] = intake
	return cfg
}

func TestValidateRecapConfig(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		task     TaskConfig
		domain   *DomainConfig  // nil → keep recapBaseCfg domain
		catalogs map[string]any // nil → no catalogs
		wantErr  string
	}{
		{
			name: "valid recap",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity": "lot",
					"columns": []any{
						map[string]any{"field": "numeroFir", "title": "FIR"},
						map[string]any{"field": "netWeight"},
					},
				},
			},
		},
		{
			name: "reserved id column",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity": "lot",
					"columns": []any{
						map[string]any{"field": "id", "title": "Id"},
						map[string]any{"field": "numeroFir"},
					},
				},
			},
		},
		{
			name: "task without recap ok",
			task: TaskConfig{"id": "arrive"},
		},
		{
			name: "empty recap ok",
			task: TaskConfig{"id": "arrive", "recap": map[string]any{}},
		},
		{
			name: "unknown kind",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity":  "pallet",
					"columns": []any{map[string]any{"field": "weight"}},
				},
			},
			wantErr: "not in domain.entities",
		},
		{
			name: "column on a ref",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity":  "lot",
					"columns": []any{map[string]any{"field": "truckId"}},
				},
			},
			domain: &DomainConfig{Entities: map[string]EntityKindSpec{
				"lot":   {Refs: map[string]string{"truckId": "truck"}},
				"truck": {Fields: []string{"truckWeight"}},
			}},
		},
		{
			name: "unknown field",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity":  "lot",
					"columns": []any{map[string]any{"field": "missingField"}},
				},
			},
			wantErr: "not a fact of domain.entities.lot",
		},
		{
			name: "empty columns",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity":  "lot",
					"columns": []any{},
				},
			},
			wantErr: "at least one column",
		},
		{
			name: "missing fields list on kind",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity":  "lot",
					"columns": []any{map[string]any{"field": "numeroFir"}},
				},
			},
			domain:  &DomainConfig{Entities: map[string]EntityKindSpec{"lot": {}}},
			wantErr: "must declare fields",
		},
		{
			name: "duplicate column fields",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity": "lot",
					"columns": []any{
						map[string]any{"field": "numeroFir"},
						map[string]any{"field": "numeroFir", "title": "again"},
					},
				},
			},
			wantErr: "duplicate",
		},
		{
			name: "labelsFrom known catalog",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity": "lot",
					"columns": []any{
						map[string]any{"field": "numeroFir", "labelsFrom": "clients"},
					},
				},
			},
			catalogs: map[string]any{
				"clients": []any{
					map[string]any{"key": "CO", "label": "Comieco"},
				},
			},
		},
		{
			name: "labelsFrom unknown catalog",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity": "lot",
					"columns": []any{
						map[string]any{"field": "numeroFir", "labelsFrom": "missing"},
					},
				},
			},
			wantErr: "catalog \"missing\" missing",
		},
		{
			name: "labelsFrom non-list catalog",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity": "lot",
					"columns": []any{
						map[string]any{"field": "numeroFir", "labelsFrom": "clients"},
					},
				},
			},
			catalogs: map[string]any{
				"clients": map[string]any{"CO": "Comieco"},
			},
			wantErr: "must be a list of objects",
		},
		{
			name: "labelsFrom row missing label",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity": "lot",
					"columns": []any{
						map[string]any{"field": "numeroFir", "labelsFrom": "clients"},
					},
				},
			},
			catalogs: map[string]any{
				"clients": []any{
					map[string]any{"key": "CO"},
				},
			},
			wantErr: "missing label",
		},
		{
			name: "labelsFrom on reserved id",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity": "lot",
					"columns": []any{
						map[string]any{"field": "id", "labelsFrom": "clients"},
						map[string]any{"field": "numeroFir"},
					},
				},
			},
			catalogs: map[string]any{
				"clients": []any{
					map[string]any{"key": "CO", "label": "Comieco"},
				},
			},
			wantErr: "labelsFrom not allowed on reserved field \"id\"",
		},
		{
			name: "labelsFrom empty string",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity": "lot",
					"columns": []any{
						map[string]any{"field": "numeroFir", "labelsFrom": "  "},
					},
				},
			},
			wantErr: "labelsFrom must be a non-empty catalog id",
		},
		{
			name: "labelsFrom non-string",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity": "lot",
					"columns": []any{
						map[string]any{"field": "numeroFir", "labelsFrom": map[string]any{"from": "clients"}},
					},
				},
			},
			wantErr: "labelsFrom must be a non-empty catalog id",
		},
		{
			name: "format check ok",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity": "lot",
					"columns": []any{
						map[string]any{"field": "numeroFir", "format": "check"},
					},
				},
			},
		},
		{
			name: "unknown format rejected",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity": "lot",
					"columns": []any{
						map[string]any{"field": "numeroFir", "format": "badge"},
					},
				},
			},
			wantErr: `format "badge" is not supported`,
		},
		{
			name: "format with labelsFrom rejected",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity": "lot",
					"columns": []any{
						map[string]any{"field": "numeroFir", "format": "check", "labelsFrom": "clients"},
					},
				},
			},
			catalogs: map[string]any{
				"clients": []any{
					map[string]any{"key": "CO", "label": "Comieco"},
				},
			},
			wantErr: "cannot combine with labelsFrom",
		},
		{
			name: "format on reserved id rejected",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity": "lot",
					"columns": []any{
						map[string]any{"field": "id", "format": "check"},
						map[string]any{"field": "numeroFir"},
					},
				},
			},
			wantErr: "format not allowed on reserved field \"id\"",
		},
		{
			name: "unknown column key rejected",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity": "lot",
					"columns": []any{
						map[string]any{"field": "numeroFir", "formatt": "check"},
					},
				},
			},
			wantErr: `unknown key "formatt"`,
		},
		{
			name: "groupBy rejected",
			task: TaskConfig{
				"id": "arrive",
				"recap": map[string]any{
					"entity":  "lot",
					"columns": []any{map[string]any{"field": "numeroFir"}},
					"groupBy": "material",
				},
			},
			wantErr: "groupBy is rejected; author scope",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := recapBaseCfg(tc.task)
			if tc.domain != nil {
				cfg.Domain = *tc.domain
			}
			if tc.catalogs != nil {
				cfg.Catalogs = tc.catalogs
			}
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

func TestValidateOrgConfigRunsRecap(t *testing.T) {
	t.Parallel()
	cfg := recapBaseCfg(TaskConfig{
		"id": "arrive",
		"recap": map[string]any{
			"entity":  "ghost",
			"columns": []any{map[string]any{"field": "x"}},
		},
	})
	err := ValidateOrgConfig(cfg)
	if err == nil || !strings.Contains(err.Error(), "not in domain.entities") {
		t.Fatalf("ValidateOrgConfig err=%v, want recap rejection", err)
	}
}

func TestDomainConfigFieldsByKind(t *testing.T) {
	t.Parallel()
	got := DomainConfig{Entities: map[string]EntityKindSpec{
		"lot":   {Fields: []string{"a", "b"}},
		"truck": {},
	}}.fieldsByKind()
	if len(got["lot"]) != 2 || got["lot"][0] != "a" || got["lot"][1] != "b" {
		t.Fatalf("lot fields = %#v", got["lot"])
	}
	if _, ok := got["truck"]; ok {
		t.Fatalf("truck without fields must be omitted, got %#v", got)
	}
}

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

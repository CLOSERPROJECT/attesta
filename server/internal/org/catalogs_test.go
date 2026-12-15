package org

import (
	"testing"
)

func TestOrgConfigCatalogsJSONRoundTrip(t *testing.T) {
	raw := []byte(`{
		"id": "c",
		"version": "1",
		"catalogs": {
			"tareKinds": [{"key": "euro", "label": "euro (25 kg)", "weight": 25}],
			"clients": [{"key": "NO", "label": "Nord"}]
		},
		"jobs": {}
	}`)
	var cfg OrgConfig
	if err := cfg.UnmarshalJSON(raw); err != nil {
		t.Fatal(err)
	}
	tare, _ := cfg.Catalogs["tareKinds"].([]any)
	if len(tare) != 1 {
		t.Fatalf("catalogs.tareKinds = %#v", tare)
	}
	row, _ := tare[0].(map[string]any)
	if row["key"] != "euro" || row["weight"] != float64(25) {
		t.Fatalf("tareKinds[0] = %#v", row)
	}
}

func TestDomainBindingsExposeCatalogs(t *testing.T) {
	bindings := newExprDomain(EmptyDomain(), map[string]any{
		"tareKinds": []any{
			map[string]any{"key": "euro", "label": "euro (25 kg)", "weight": 25},
		},
	}, "").bindings("inst-1", nil)
	catalogs, ok := bindings["catalogs"].(map[string]any)
	if !ok {
		t.Fatalf("bindings.catalogs = %#v", bindings["catalogs"])
	}
	tare, _ := catalogs["tareKinds"].([]any)
	if len(tare) != 1 {
		t.Fatalf("catalogs.tareKinds = %#v", tare)
	}
	got, err := evaluateExpr(
		`$filter($catalogs.tareKinds, function($t){$t.key = "euro"})[0].weight`,
		map[string]any{},
		bindings,
	)
	if err != nil {
		t.Fatal(err)
	}
	if got != 25 {
		t.Fatalf("$catalogs tare weight = %#v, want 25", got)
	}
}

func TestDomainBindingsEmptyCatalogsWhenNil(t *testing.T) {
	bindings := newExprDomain(EmptyDomain(), nil, "").bindings("", nil)
	catalogs, ok := bindings["catalogs"].(map[string]any)
	if !ok || len(catalogs) != 0 {
		t.Fatalf("nil catalogs → empty map, got %#v", bindings["catalogs"])
	}
}

func TestRunTransformBindingsIncludeCatalogs(t *testing.T) {
	domain := EmptyDomain()
	putKind(&domain, "lot", EntityMap{})
	got, err := RunTransform(domain, RunTransformInput{
		JobInstanceID: "L1",
		Facts:         map[string]any{},
		Transform: []any{
			map[string]any{
				"op":     "mint",
				"entity": "lot",
				"id":     "'L1'",
				"set": map[string]any{
					"note": `$filter($catalogs.tareKinds, function($t){$t.key = "euro"})[0].weight`,
				},
			},
		},
		Entities: map[string]EntityKindSpec{"lot": {}},
		Catalogs: map[string]any{
			"tareKinds": []any{
				map[string]any{"key": "euro", "label": "euro (25 kg)", "weight": 25},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Bindings["catalogs"].(map[string]any); !ok {
		t.Fatalf("transform bindings missing catalogs: %#v", got.Bindings)
	}
	if len(got.Request.Ops) != 1 {
		t.Fatalf("ops = %#v", got.Request.Ops)
	}
	mint, ok := got.Request.Ops[0].(MintOp)
	if !ok {
		t.Fatalf("op = %#v", got.Request.Ops[0])
	}
	if mint.Set["note"] != 25 {
		t.Fatalf("set.note = %#v, want 25 from $catalogs", mint.Set["note"])
	}
}

func TestBuildFormBindingsNoTareKindsInjection(t *testing.T) {
	domain := EmptyDomain()
	putKind(&domain, "lot", EntityMap{"L1": {"client": "NO"}})
	bindings := buildFormBindings(newExprDomain(domain, map[string]any{
		"tareKinds": []any{
			map[string]any{"key": "euro", "label": "euro (25 kg)", "weight": 25},
			map[string]any{"key": "industrial", "label": "industriale (30 kg)", "weight": 30},
		},
	}, ""), ActionableTaskRef{
		JobID: "intake", TaskID: "palletWeight", JobInstanceID: "L1",
	}, nil)
	domainBag, _ := bindings["domain"].(map[string]any)
	if _, has := domainBag["tareKinds"]; has {
		t.Fatal("buildFormBindings must not copy tareKinds into domain")
	}
	catalogs, _ := bindings["catalogs"].(map[string]any)
	tare, _ := catalogs["tareKinds"].([]any)
	if len(tare) != 2 {
		t.Fatalf("bindings.catalogs.tareKinds = %#v", tare)
	}
}

func TestResolveReadWhereUsesCatalogs(t *testing.T) {
	domain := domainFromKinds(map[string]EntityMap{
		"lot": {
			"L1": {"client": "NO"},
			"L2": {"client": "SU"},
		},
	})
	ids, err := newExprDomain(domain, map[string]any{
		"clients": []any{
			map[string]any{"key": "nord", "label": "NO"},
		},
	}, "").resolveRead(ReadDef{
		Entity: EntityType("lot"),
		Where:  `client = $filter($catalogs.clients, function($c){$c.key = "nord"})[0].label`,
		Key:    "id",
	}, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != "L1" {
		t.Fatalf("ids = %#v, want [L1] via $catalogs", ids)
	}
}

func TestRunSubmitHTTPEffectsUsesCatalogs(t *testing.T) {
	port := &recordingHttpPort{responses: []HttpPortResponse{{URL: "blob:ok"}}}
	result := runSubmitHTTPEffects(t.Context(), port, []SubmitHttpEffect{
		{
			Method: `"POST"`,
			URL:    `"/" & $filter($catalogs.clients, function($c){$c.key = "nord"})[0].label`,
			Label:  `"L"`,
			Action: "link",
		},
	}, map[string]any{}, nil, newExprDomain(EmptyDomain(), map[string]any{
		"clients": []any{
			map[string]any{"key": "nord", "label": "NO"},
		},
	}, ""), "", "feragame")
	if len(result.Errors) != 0 {
		t.Fatalf("errors = %#v", result.Errors)
	}
	if len(port.calls) != 1 || port.calls[0].URL != "/NO" {
		t.Fatalf("calls = %#v, want URL /NO from $catalogs", port.calls)
	}
}

func TestBuildTaskFormBundleExposesCatalogsNotTaskTareKinds(t *testing.T) {
	cfg := OrgConfig{
		ID:      "probe",
		Version: "1",
		Catalogs: map[string]any{
			"tareKinds": []any{
				map[string]any{"key": "euro", "label": "euro (25 kg)", "weight": 25},
			},
		},
		Jobs: OrderedObject{
			Keys: []string{"intake"},
			Values: map[string]any{
				"intake": Job{
					Repeatable: true,
					InstanceID: `"x"`,
					Label:      `"x"`,
					Tasks: []TaskConfig{
						{
							"id":    "register",
							"roles": []any{"administration"},
							"schema": map[string]any{
								"type":       "object",
								"properties": map[string]any{},
							},
							"tareKinds": []any{
								map[string]any{"key": "euro", "label": "task-local", "weight": 99},
							},
						},
					},
				},
			},
		},
	}
	bundle, err := BuildTaskFormBundle(cfg, EmptyDomain(), ActionableTaskRef{
		JobID: "intake", TaskID: "register",
	})
	if err != nil {
		t.Fatal(err)
	}
	domainBag, _ := bundle.Bindings["domain"].(map[string]any)
	if _, has := domainBag["tareKinds"]; has {
		t.Fatal("Task-local tareKinds must not land in bindings.domain")
	}
	catalogs, _ := bundle.Bindings["catalogs"].(map[string]any)
	tare, _ := catalogs["tareKinds"].([]any)
	if len(tare) != 1 {
		t.Fatalf("bindings.catalogs.tareKinds = %#v, want org catalogs", tare)
	}
	row, _ := tare[0].(map[string]any)
	if row["weight"] != float64(25) && row["weight"] != 25 {
		t.Fatalf("bindings.catalogs.tareKinds[0] = %#v, want org weight 25", row)
	}
}

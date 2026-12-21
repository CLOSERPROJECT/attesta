package org

import (
	"testing"
)

func TestFeragameFixtureSelectsProjectFromCatalogs(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	domain := EmptyDomain()
	putKind(&domain, "lot", EntityMap{"L1": {"status": "open", "truckId": "T1"}})
	putKind(&domain, "pallet", EntityMap{
		"P1": {"lotId": "L1", "weight": 100.0},
	})

	weigh, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "lot_processing", TaskID: "weigh", JobInstanceID: "L1",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	weighProps, _ := weigh.Schema["properties"].(map[string]any)
	tare, _ := weighProps["tareKind"].(map[string]any)
	tareEnum := schemaStringEnum(tare)
	if len(tareEnum) != 3 || tareEnum[0] != "industrial" || tareEnum[1] != "euro" || tareEnum[2] != "custom" {
		t.Fatalf("weigh tareKind enum = %#v", tareEnum)
	}
	tareUi, _ := weigh.UiSchema["tareKind"].(map[string]any)
	tareOpts, _ := tareUi["ui:options"].(map[string]any)
	tareNames := schemaStringList(tareOpts["enumNames"])
	if len(tareNames) != 3 || tareNames[2] != "personalizzato" {
		t.Fatalf("weigh tareKind enumNames = %#v", tareNames)
	}
	idoneita, _ := weighProps["idoneita"].(map[string]any)
	if got := schemaStringEnum(idoneita); len(got) != 2 || got[0] != "NIR" || got[1] != "IR" {
		t.Fatalf("weigh idoneita enum = %#v", got)
	}

	reg, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "intake", TaskID: "register", JobInstanceID: "T1",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	regProps, _ := reg.Schema["properties"].(map[string]any)
	client, _ := regProps["client"].(map[string]any)
	clientEnum := schemaStringEnum(client)
	if len(clientEnum) < 2 || clientEnum[0] != "CO" {
		t.Fatalf("register client enum = %#v", clientEnum)
	}

	container, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "lot_processing", TaskID: "containerReg", JobInstanceID: "L1",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	cProps, _ := container.Schema["properties"].(map[string]any)
	material, _ := cProps["material"].(map[string]any)
	matEnum := schemaStringEnum(material)
	if len(matEnum) != 10 || matEnum[0] != "polvereDiVetro" {
		t.Fatalf("containerReg material enum = %#v", matEnum)
	}
	if !contains(matEnum, "vetroGrosso") || !contains(matEnum, "cavi") {
		t.Fatalf("containerReg material enum = %#v, want vetroGrosso and cavi", matEnum)
	}
	matUi, _ := container.UiSchema["material"].(map[string]any)
	matOpts, _ := matUi["ui:options"].(map[string]any)
	matNames := schemaStringList(matOpts["enumNames"])
	if len(matNames) != 10 || matNames[0] != "Polvere di vetro" {
		t.Fatalf("containerReg material enumNames = %#v", matNames)
	}
	if !contains(matNames, "Vetro grosso") || !contains(matNames, "Cavi") {
		t.Fatalf("containerReg material enumNames = %#v, want Vetro grosso and Cavi", matNames)
	}

	mark, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "lot_processing", TaskID: "markProgress", JobInstanceID: "L1",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	assertMarkProgressCellMapBundle(t, mark)
}

func TestProjectTaskFormEnumCatalogsFillsEnumAndNames(t *testing.T) {
	catalogs := map[string]any{
		"clients": []any{
			map[string]any{"key": "CO", "label": "CO"},
			map[string]any{"key": "DA", "label": "DA"},
		},
	}
	projected, err := projectTaskForm(newExprDomain(EmptyDomain(), catalogs, ""), map[string]any{
		"enumCatalogs": map[string]any{"client": "clients"},
		"schema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"client": map[string]any{"type": "string", "title": "Cliente"},
			},
		},
		"uiSchema": map[string]any{
			"client": map[string]any{"ui:options": map[string]any{}},
		},
	}, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	props, _ := projected.Schema["properties"].(map[string]any)
	client, _ := props["client"].(map[string]any)
	gotEnum := schemaStringEnum(client)
	if len(gotEnum) != 2 || gotEnum[0] != "CO" || gotEnum[1] != "DA" {
		t.Fatalf("enum = %#v, want [CO DA]", gotEnum)
	}
	clientUi, _ := projected.UiSchema["client"].(map[string]any)
	opts, _ := clientUi["ui:options"].(map[string]any)
	names := schemaStringList(opts["enumNames"])
	if len(names) != 2 || names[0] != "CO" || names[1] != "DA" {
		t.Fatalf("enumNames = %#v, want [CO DA]", names)
	}
}

func TestProjectTaskFormEnumCatalogsStampsDynamicMapTemplate(t *testing.T) {
	catalogs := map[string]any{
		"progress": []any{
			map[string]any{"key": "partial", "label": "Parziale"},
			map[string]any{"key": "done", "label": "Fatto"},
		},
	}
	domain := domainFromKinds(map[string]EntityMap{
		"pallet": {"P1": {"lotId": "L1", "weight": 10.0}},
	})
	projected, err := projectTaskForm(newExprDomain(domain, catalogs, ""), map[string]any{
		"enumCatalogs": map[string]any{"progress": "progress"},
		"dynamicProperties": map[string]any{
			"progress": map[string]any{"read": "rows"},
		},
		"reads": map[string]any{
			"rows": map[string]any{"entity": "pallet", "where": `lotId = "L1"`, "key": "id"},
		},
		"schema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"progress": map[string]any{
					"type":                 "object",
					"additionalProperties": map[string]any{},
				},
			},
		},
		"uiSchema": map[string]any{
			"progress": map[string]any{
				"additionalProperties": map[string]any{
					"ui:options": map[string]any{"placeholder": "–"},
				},
			},
		},
	}, "L1", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	props, _ := projected.Schema["properties"].(map[string]any)
	progress, _ := props["progress"].(map[string]any)
	concrete, _ := progress["properties"].(map[string]any)
	cell, _ := concrete["P1"].(map[string]any)
	gotEnum := schemaStringEnum(cell)
	if len(gotEnum) != 2 || gotEnum[0] != "partial" || gotEnum[1] != "done" {
		t.Fatalf("cell enum = %#v, want [partial done]", gotEnum)
	}
	propUi, _ := projected.UiSchema["progress"].(map[string]any)
	cellUi, _ := propUi["P1"].(map[string]any)
	opts, _ := cellUi["ui:options"].(map[string]any)
	names := schemaStringList(opts["enumNames"])
	if len(names) != 2 || names[0] != "Parziale" || names[1] != "Fatto" {
		t.Fatalf("cell enumNames = %#v, want [Parziale Fatto]", names)
	}
	if opts["placeholder"] != "–" {
		t.Fatalf("placeholder clobbered: %#v", opts["placeholder"])
	}
}

func TestProjectTaskFormEnumCatalogsAppendsFormOnlyExtras(t *testing.T) {
	catalogs := map[string]any{
		"tareKinds": []any{
			map[string]any{"key": "industrial", "label": "industriale (25 kg)", "weight": 25},
			map[string]any{"key": "euro", "label": "euro (20 kg)", "weight": 20},
		},
	}
	projected, err := projectTaskForm(newExprDomain(EmptyDomain(), catalogs, ""), map[string]any{
		"enumCatalogs": map[string]any{
			"tareKind": map[string]any{
				"from": "tareKinds",
				"append": []any{
					map[string]any{"key": "custom", "label": "personalizzato"},
				},
			},
		},
		"schema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"tareKind": map[string]any{"type": "string", "title": "Tara"},
			},
		},
	}, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	props, _ := projected.Schema["properties"].(map[string]any)
	tare, _ := props["tareKind"].(map[string]any)
	gotEnum := schemaStringEnum(tare)
	wantEnum := []string{"industrial", "euro", "custom"}
	if len(gotEnum) != len(wantEnum) {
		t.Fatalf("enum = %#v, want %#v", gotEnum, wantEnum)
	}
	for i, want := range wantEnum {
		if gotEnum[i] != want {
			t.Fatalf("enum = %#v, want %#v", gotEnum, wantEnum)
		}
	}
	tareUi, _ := projected.UiSchema["tareKind"].(map[string]any)
	opts, _ := tareUi["ui:options"].(map[string]any)
	names := schemaStringList(opts["enumNames"])
	wantNames := []string{"industriale (25 kg)", "euro (20 kg)", "personalizzato"}
	if len(names) != len(wantNames) {
		t.Fatalf("enumNames = %#v, want %#v", names, wantNames)
	}
	for i, want := range wantNames {
		if names[i] != want {
			t.Fatalf("enumNames = %#v, want %#v", names, wantNames)
		}
	}
}

func TestProjectTaskFormEnumCatalogsOmitsEmptyEnum(t *testing.T) {
	// Ajv rejects empty enum arrays ("enum undefined") and crashes SPA mount.
	catalogs := map[string]any{
		"clients": []any{},
	}
	projected, err := projectTaskForm(newExprDomain(EmptyDomain(), catalogs, ""), map[string]any{
		"enumCatalogs": map[string]any{"client": "clients"},
		"schema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"client": map[string]any{"type": "string", "title": "Cliente"},
			},
		},
		"uiSchema": map[string]any{
			"client": map[string]any{"ui:options": map[string]any{}},
		},
	}, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	props, _ := projected.Schema["properties"].(map[string]any)
	client, _ := props["client"].(map[string]any)
	if _, has := client["enum"]; has {
		t.Fatalf("empty catalog must omit enum, got %#v", client)
	}
	clientUi, _ := projected.UiSchema["client"].(map[string]any)
	opts, _ := clientUi["ui:options"].(map[string]any)
	if _, has := opts["enumNames"]; has {
		t.Fatalf("empty catalog must omit enumNames, got %#v", opts)
	}
}

func TestPrepEnumCatalogsRejectsUnknownProgressKey(t *testing.T) {
	// markProgress-shaped: cell template is type:string only; enum comes from catalogs.
	catalogs := map[string]any{
		"progress": []any{
			map[string]any{"key": "partial", "label": "Parziale"},
			map[string]any{"key": "done", "label": "Fatto"},
		},
	}
	task := map[string]any{
		"enumCatalogs": map[string]any{"progress": "progress"},
		"dynamicProperties": map[string]any{
			"progress": map[string]any{"read": "rows"},
		},
		"schema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"progress": map[string]any{
					"type":                 "object",
					"additionalProperties": map[string]any{"type": "string"},
				},
			},
		},
	}
	got, err := prepTaskSubmission(task, map[string]any{
		"progress": map[string]any{"P1": "done"},
	}, []string{"P1"}, catalogs)
	if err != nil {
		t.Fatal(err)
	}
	if got.Facts["P1"] != "done" {
		t.Fatalf("facts = %#v, want P1=done", got.Facts)
	}
	_, err = prepTaskSubmission(task, map[string]any{
		"progress": map[string]any{"P1": "unknown"},
	}, []string{"P1"}, catalogs)
	if err == nil {
		t.Fatal("unknown progress key must be rejected")
	}
}

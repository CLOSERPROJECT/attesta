package org

import (
	"testing"
)

func weighLeafTask(t *testing.T) map[string]any {
	t.Helper()
	lp := lotProcessingJob(t)
	task, ok := TaskByID(lp.Tasks, "weigh")
	if !ok {
		t.Fatal("weigh leaf missing")
	}
	return task
}

func weighSchema(t *testing.T) map[string]any {
	t.Helper()
	task := weighLeafTask(t)
	schema, _ := task["schema"].(map[string]any)
	if schema == nil {
		t.Fatal("weigh schema missing")
	}
	return schema
}

func TestWeighSchemaCustomTareUnderDependencies(t *testing.T) {
	schema := weighSchema(t)
	props, _ := schema["properties"].(map[string]any)
	if _, has := props["customTareWeight"]; has {
		t.Fatal("customTareWeight must live under dependencies.tareKind oneOf, not root properties")
	}
	tare, _ := props["tareKind"].(map[string]any)
	if tare == nil || tare["type"] != "string" {
		t.Fatalf("tareKind = %#v, want string", tare)
	}
	deps, _ := schema["dependencies"].(map[string]any)
	tareDep, _ := deps["tareKind"].(map[string]any)
	if tareDep == nil {
		t.Fatal("dependencies.tareKind missing")
	}
	oneOf, _ := tareDep["oneOf"].([]any)
	if len(oneOf) != 2 {
		t.Fatalf("dependencies.tareKind.oneOf = %#v, want 2 branches", oneOf)
	}
	var customBranch map[string]any
	for _, raw := range oneOf {
		branch, _ := raw.(map[string]any)
		branchProps, _ := branch["properties"].(map[string]any)
		if _, has := branchProps["customTareWeight"]; has {
			customBranch = branch
			break
		}
	}
	if customBranch == nil {
		t.Fatal("oneOf branch with customTareWeight missing")
	}
	req, _ := customBranch["required"].([]any)
	if len(req) != 1 || req[0] != "customTareWeight" {
		t.Fatalf("custom branch required = %#v, want [customTareWeight]", req)
	}
	customProp, _ := customBranch["properties"].(map[string]any)["customTareWeight"].(map[string]any)
	if customProp == nil || customProp["type"] != "number" {
		t.Fatalf("customTareWeight = %#v, want number", customProp)
	}
	exMax, ok := customProp["exclusiveMaximum"].(map[string]any)
	if !ok || exMax["$data"] != "1/weight" {
		t.Fatalf("customTareWeight.exclusiveMaximum = %#v, want {$data: 1/weight}", customProp["exclusiveMaximum"])
	}
	tareEnum, _ := customBranch["properties"].(map[string]any)["tareKind"].(map[string]any)["enum"].([]any)
	if len(tareEnum) != 1 || tareEnum[0] != "custom" {
		t.Fatalf("custom branch tareKind.enum = %#v, want [custom]", tareEnum)
	}
}

func TestWeighSchemaWeightExclusiveMinimumFromResolvedTare(t *testing.T) {
	schema := weighSchema(t)
	props, _ := schema["properties"].(map[string]any)
	weight, _ := props["weight"].(map[string]any)
	exMin, ok := weight["exclusiveMinimum"].(map[string]any)
	if !ok || exMin["$data"] != "1/resolvedTareWeight" {
		t.Fatalf("weight.exclusiveMinimum = %#v, want {$data: 1/resolvedTareWeight}", weight["exclusiveMinimum"])
	}
	resolved, _ := props["resolvedTareWeight"].(map[string]any)
	if resolved == nil || resolved["type"] != "number" {
		t.Fatalf("resolvedTareWeight = %#v, want number", resolved)
	}
	task := weighLeafTask(t)
	derived, _ := task["derived"].(map[string]any)
	if _, ok := derived["resolvedTareWeight"].(map[string]any); !ok {
		t.Fatal("derived.resolvedTareWeight missing")
	}
	ui, _ := task["uiSchema"].(map[string]any)
	hidden, _ := ui["resolvedTareWeight"].(map[string]any)
	comps, _ := hidden["ui:components"].(map[string]any)
	if comps["numberField"] != "hiddenField" {
		t.Fatalf("resolvedTareWeight ui:components = %#v", hidden)
	}
}

func TestWeighDerivedPanelCountUsesCustomTare(t *testing.T) {
	task := weighLeafTask(t)
	derived, _ := task["derived"].(map[string]any)
	panel, _ := derived["panelCount"].(map[string]any)
	expr, _ := panel["expr"].(string)
	if expr == "" {
		t.Fatal("derived.panelCount.expr empty")
	}
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	bindings := ExprBindings{
		"data": map[string]any{
			"averagePanelWeight": 20.0,
			"tareKind":           "custom",
			"customTareWeight":   15.0,
			"weight":             415.0,
		},
		"catalogs": cfg.Catalogs,
	}
	got, err := evaluateExpr(expr, map[string]any{}, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if got != float64(20) {
		t.Fatalf("custom panelCount = %#v, want 20 (floor((415-15)/20))", got)
	}

	bindings["data"] = map[string]any{
		"averagePanelWeight": 20.0,
		"tareKind":           "industrial",
		"weight":             415.0,
	}
	got, err = evaluateExpr(expr, map[string]any{}, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if got != float64(19) {
		t.Fatalf("industrial panelCount = %#v, want 19 (floor((415-25)/20))", got)
	}

	bindings["data"] = map[string]any{
		"averagePanelWeight": 20.0,
		"tareKind":           "custom",
		"weight":             415.0,
	}
	got, err = evaluateExpr(expr, map[string]any{}, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("custom without tare kg must be undefined; got %#v", got)
	}
}

func TestWeighUiSchemaKeepsCustomTareInOrder(t *testing.T) {
	task := weighLeafTask(t)
	ui, _ := task["uiSchema"].(map[string]any)
	opts, _ := ui["ui:options"].(map[string]any)
	order, _ := opts["order"].([]any)
	want := []any{"palletId", "weight", "averagePanelWeight", "tareKind", "customTareWeight", "idoneita", "panelCount", "resolvedTareWeight", "*"}
	if len(order) != len(want) {
		t.Fatalf("order = %#v, want %#v", order, want)
	}
	for i, id := range want {
		if order[i] != id {
			t.Fatalf("order = %#v, want %#v", order, want)
		}
	}
}

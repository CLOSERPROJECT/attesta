package main

import (
	"encoding/json"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestSubstepOverrideEffectiveSchemaAndCanonicalWorkflowUnchanged(t *testing.T) {
	store := NewMemoryStore()
	server, processID, _ := newServerForCompleteTests(t, store, fakeAuthorizer{})
	cfg := testFormataRuntimeConfig()
	cfg.Workflow.Steps[0].Substep[0].Schema = map[string]interface{}{"type": "object", "properties": map[string]interface{}{"canonical": map[string]interface{}{"type": "string"}}}
	server.configProvider = func() (RuntimeConfig, error) { return cfg, nil }

	saveSubstepOverrideForTest(t, server, processID, "1.1", `{"type":"object","properties":{"local":{"type":"string"}}}`, `{}`, "local reason")
	id, _ := primitive.ObjectIDFromHex(processID)
	process, _ := store.SnapshotProcess(id)
	process.Progress = normalizeProgressKeys(process.Progress)
	process.Overrides = normalizeSubstepOverrideKeys(process.Overrides)
	actions := buildSubstepViews(cfg.Workflow, &process, "workflow", "", Actor{ID: "u1", Role: "dep1", RoleSlugs: []string{"dep1"}}, map[roleMetaKey]RoleMeta{}, nil)
	if len(actions) == 0 || !strings.Contains(actions[0].FormSchema, "local") {
		t.Fatalf("effective form schema = %q", actions[0].FormSchema)
	}
	if _, ok := cfg.Workflow.Steps[0].Substep[0].Schema["properties"].(map[string]interface{})["canonical"]; !ok {
		t.Fatalf("canonical schema changed: %#v", cfg.Workflow.Steps[0].Substep[0].Schema)
	}
}

func TestCompletedSubstepBodyViewExposesLocalAdaptationReason(t *testing.T) {
	store := NewMemoryStore()
	server, processID, _ := newServerForCompleteTests(t, store, fakeAuthorizer{})
	saveSubstepOverrideForTest(t, server, processID, "1.1", `{"type":"object"}`, `{}`, "missing field in source system")
	id, _ := primitive.ObjectIDFromHex(processID)
	process, _ := store.SnapshotProcess(id)
	process.Progress["1_1"] = ProcessStep{State: "done", Data: map[string]interface{}{"value": "ok"}}
	store.SeedProcess(process)
	process, _ = store.SnapshotProcess(id)
	process.Progress = normalizeProgressKeys(process.Progress)
	process.Overrides = normalizeSubstepOverrideKeys(process.Overrides)
	actions := buildSubstepViews(testFormataRuntimeConfig().Workflow, &process, "workflow", "", Actor{ID: "u1", Role: "dep1", RoleSlugs: []string{"dep1"}}, map[roleMetaKey]RoleMeta{}, nil)
	if !actions[0].HasOverride || !strings.Contains(actions[0].OverrideReason, "missing field") {
		t.Fatalf("adaptation reason not exposed: %#v", actions[0])
	}
}

func TestTraceabilityAndExportExposeLocalAdaptation(t *testing.T) {
	store := NewMemoryStore()
	server, processID, _ := newServerForCompleteTests(t, store, fakeAuthorizer{})
	saveSubstepOverrideForTest(t, server, processID, "1.1", `{"type":"object"}`, `{}`, "local source shape")
	id, _ := primitive.ObjectIDFromHex(processID)
	process, _ := store.SnapshotProcess(id)
	process.Progress["1_1"] = ProcessStep{State: "done", Data: map[string]interface{}{"value": "ok"}}
	store.SeedProcess(process)
	process, _ = store.SnapshotProcess(id)
	process.Progress = normalizeProgressKeys(process.Progress)
	process.Overrides = normalizeSubstepOverrideKeys(process.Overrides)

	trace := buildDPPTraceabilityView(testFormataRuntimeConfig().Workflow, &process, "workflow", map[roleMetaKey]RoleMeta{}, nil, nil)
	body := trace[0].Substeps[0].Body
	if body == nil || !body.HasOverride || body.OverrideReason != "local source shape" {
		t.Fatalf("trace adaptation fields = %#v", body)
	}
	if body.Detail.Text != "" {
		t.Fatalf("override trace should not use DetailMessage, got %q", body.Detail.Text)
	}
	export := buildNotarizedExport(testFormataRuntimeConfig().Workflow, &process)
	if export.Steps[0].Substeps[0].LocalAdaptationReason != "local source shape" {
		t.Fatalf("export adaptation reason = %#v", export.Steps[0].Substeps[0])
	}
}

func TestMemoryStoreSubstepOverrideUsesDotSafeKey(t *testing.T) {
	store := NewMemoryStore()
	server, processID, _ := newServerForCompleteTests(t, store, fakeAuthorizer{})
	saveSubstepOverrideForTest(t, server, processID, "1.1", `{"type":"object"}`, `{}`, "dot key")
	id, _ := primitive.ObjectIDFromHex(processID)
	process, _ := store.SnapshotProcess(id)
	if _, ok := process.Overrides["1_1"]; !ok {
		t.Fatalf("expected encoded override key, got %#v", process.Overrides)
	}
	override := loadSubstepOverrideForTest(t, store, processID, "1.1")
	if override.SubstepID != "1.1" {
		t.Fatalf("override substep id = %q", override.SubstepID)
	}
}

func TestSubstepOverrideHelpersCloneNestedSchemaValues(t *testing.T) {
	source := map[string]interface{}{
		"properties": map[string]interface{}{
			"name": map[string]interface{}{"type": "string"},
		},
		"order": []interface{}{"name"},
	}
	cloned := cloneInterfaceMap(source)
	cloned["properties"].(map[string]interface{})["name"].(map[string]interface{})["type"] = "number"
	cloned["order"].([]interface{})[0] = "other"
	if source["properties"].(map[string]interface{})["name"].(map[string]interface{})["type"] != "string" {
		t.Fatalf("source map was mutated: %#v", source)
	}
	if source["order"].([]interface{})[0] != "name" {
		t.Fatalf("source slice was mutated: %#v", source)
	}
}

func saveSubstepOverrideForTest(t *testing.T, server *Server, processID, substepID, schema, uiSchema, reason string) {
	t.Helper()
	id, err := primitive.ObjectIDFromHex(processID)
	if err != nil {
		t.Fatalf("process id: %v", err)
	}
	override := SubstepOverride{SubstepID: substepID, Reason: reason}
	if err := json.Unmarshal([]byte(schema), &override.Schema); err != nil {
		t.Fatalf("decode schema: %v", err)
	}
	if err := json.Unmarshal([]byte(uiSchema), &override.UISchema); err != nil {
		t.Fatalf("decode uiSchema: %v", err)
	}
	if err := server.store.SaveSubstepOverride(t.Context(), id, "workflow", substepID, override); err != nil {
		t.Fatalf("SaveSubstepOverride: %v", err)
	}
}

func loadSubstepOverrideForTest(t *testing.T, store *MemoryStore, processID, substepID string) SubstepOverride {
	t.Helper()
	id, _ := primitive.ObjectIDFromHex(processID)
	override, err := store.GetSubstepOverride(t.Context(), id, substepID)
	if err != nil {
		t.Fatalf("GetSubstepOverride: %v", err)
	}
	return *override
}

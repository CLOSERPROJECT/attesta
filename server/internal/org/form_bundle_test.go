package org

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func bundleAddress(b *TaskFormBundle) string {
	if b == nil {
		return "<nil>"
	}
	return b.JobID + "/" + b.TaskID + "@" + b.JobInstanceID
}

func TestLoadCommitJSONOmitsDomainAndConfig(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	loaded, err := loader.Load(t.Context(), FeragameScope(), FixtureAllRolesOp())
	if err != nil {
		t.Fatal(err)
	}
	loadRaw, err := json.Marshal(loaded)
	if err != nil {
		t.Fatal(err)
	}
	var loadWire map[string]any
	if err := json.Unmarshal(loadRaw, &loadWire); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"domain", "config"} {
		if _, has := loadWire[key]; has {
			t.Fatalf("Load JSON must omit %q", key)
		}
	}
	if loadWire["configId"] != "feragame-config" {
		t.Fatalf("configId = %#v", loadWire["configId"])
	}
	if _, ok := loadWire["worklist"].(map[string]any); !ok {
		t.Fatal("Load JSON missing worklist")
	}
	arr, ok := loadWire["taskFormBundles"].([]any)
	if !ok {
		t.Fatal("Load JSON missing taskFormBundles")
	}
	if len(arr) != 0 {
		t.Fatalf("home Load must omit bulk taskFormBundles, got %#v", arr)
	}
	roles, _ := loadWire["roles"].([]any)
	if len(roles) == 0 {
		t.Fatalf("Load JSON missing viewer roles: %#v", loadWire["roles"])
	}

	op := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}
	committed, err := c.Commit(t.Context(), FeragameScope(), op, CommitRequest{
		TaskPath: "intake/truckArrive",
		Value:    truckArriveValue(),
		Mint:     startingNewMint(),
	})
	if err != nil {
		t.Fatal(err)
	}
	commitRaw, err := json.Marshal(committed)
	if err != nil {
		t.Fatal(err)
	}
	var commitWire map[string]any
	if err := json.Unmarshal(commitRaw, &commitWire); err != nil {
		t.Fatal(err)
	}
	if _, has := commitWire["domain"]; has {
		t.Fatal("Commit JSON must omit domain")
	}
	if _, has := commitWire["config"]; has {
		t.Fatal("Commit JSON must omit config")
	}
	if _, ok := commitWire["worklist"].(map[string]any); !ok {
		t.Fatal("Commit JSON missing worklist")
	}
	if _, has := commitWire["taskFormBundles"]; has {
		t.Fatal("Commit JSON must omit taskFormBundles")
	}
}

func TestLoadJSONOmitsBulkTaskFormBundlesWhenCanStart(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	if _, err := SeedFixtureConfigStore(configs); err != nil {
		t.Fatal(err)
	}
	loader := &DomainLoader{Domains: domains, Configs: configs}
	op := FixtureAllRolesOp()
	result, err := loader.Load(t.Context(), FeragameScope(), op)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := worklistJobByID(result.Worklist, "workingDay"); ok {
		t.Fatal("workingDay Job must be absent")
	}
	intake, ok := worklistJobByID(result.Worklist, "intake")
	if !ok || !intake.CanStart {
		t.Fatalf("intake canStart = %#v, want true on empty domain", intake)
	}
	if len(result.TaskFormBundles) != 0 {
		t.Fatalf("home Load bundles = %#v, want empty (lazy task-form)", result.TaskFormBundles)
	}
	if len(result.Roles) == 0 {
		t.Fatal("Load must ship viewer roles for the todo vs active split")
	}

	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	arr, ok := wire["taskFormBundles"].([]any)
	if !ok || len(arr) != 0 {
		t.Fatalf("Load JSON taskFormBundles = %#v, want []", wire["taskFormBundles"])
	}
}

func TestLoadOmitsBulkWhileAddressedFetchServesTodo(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	all := FixtureAllRolesOp()
	truckID := commitTruckArrive(t, c)

	result, err := loader.Load(t.Context(), FeragameScope(), all)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.TaskFormBundles) != 0 {
		t.Fatalf("home Load must omit bulk bundles; got %#v", addresses(result.TaskFormBundles))
	}

	provisional, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), all, "intake", "register", truckID)
	if err != nil || provisional == nil {
		t.Fatalf("addressed register: %v %#v", err, provisional)
	}
	// Parallel trucks: Nuovo camion / provisional truckArrive stays todo.
	if _, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), all, "intake", "truckArrive", ""); err != nil {
		t.Fatalf("provisional truckArrive while prior incomplete: %v", err)
	}
	if _, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), all, "intake", "truckArrive", truckID); err == nil {
		t.Fatal("done truckArrive must be forbidden on addressed fetch")
	}
}

func addresses(bundles []*TaskFormBundle) []string {
	out := make([]string, 0, len(bundles))
	for _, b := range bundles {
		out = append(out, bundleAddress(b))
	}
	return out
}

func TestLoadTaskBundlePalletWeightFlatForm(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	_, loadID, _ := commitIntakeThroughLotsClosed(t, c)
	_ = commitFirstWeigh(t, c, loadID)
	home, err := loader.Load(t.Context(), FeragameScope(), FixtureAllRolesOp())
	if err != nil {
		t.Fatal(err)
	}
	if len(home.TaskFormBundles) != 0 {
		t.Fatalf("home Load must omit bulk; got %#v", addresses(home.TaskFormBundles))
	}
	bundle, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), FixtureAllRolesOp(), "lot_processing", "weigh", loadID)
	if err != nil || bundle == nil {
		t.Fatalf("missing weigh: %v", err)
	}
	if bundle.Surface != "live" {
		t.Fatalf("surface = %q", bundle.Surface)
	}
	if len(bundle.RowIDs) != 0 {
		t.Fatalf("flat weigh must not project map rowIds; got %#v", bundle.RowIDs)
	}
	if bundle.ProjectionKey != "" {
		t.Fatalf("flat weigh projectionKey must be empty; got %q", bundle.ProjectionKey)
	}
	if rule, ok := bundle.Derived["panelCount"]; !ok || rule.Expr == "" {
		t.Fatalf("derived panelCount = %#v", bundle.Derived)
	}
	domainBound, _ := bundle.Bindings["domain"].(map[string]any)
	if _, has := domainBound["tareKinds"]; has {
		t.Fatal("bindings.domain must not inject tareKinds")
	}
	catalogsBound, _ := bundle.Bindings["catalogs"].(map[string]any)
	if catalogsBound == nil {
		t.Fatal("bindings.catalogs missing")
	}
	tare, _ := catalogsBound["tareKinds"].([]any)
	if len(tare) == 0 {
		t.Fatalf("bindings.catalogs.tareKinds = %#v", catalogsBound["tareKinds"])
	}
	foundEuro := false
	for _, raw := range tare {
		row, _ := raw.(map[string]any)
		if row["key"] == "euro" {
			foundEuro = true
			break
		}
	}
	if !foundEuro {
		t.Fatalf("bindings.catalogs.tareKinds missing euro: %#v", tare)
	}
	if load, ok := domainBound["lot"].(map[string]any); !ok || len(load) == 0 {
		t.Fatalf("bindings.domain.lot = %#v, want minted lot kind", domainBound["lot"])
	}
	if _, has := domainBound["submissions"]; has {
		t.Fatalf("bindings.domain.submissions = %#v, want absent", domainBound["submissions"])
	}
	if _, has := bundle.InitialData["weights"]; has {
		t.Fatalf("flat weigh must not seed weights map; got %#v", bundle.InitialData)
	}
	if bundle.InitialData["averagePanelWeight"] != 20 {
		t.Fatalf("averagePanelWeight default = %#v, want 20", bundle.InitialData["averagePanelWeight"])
	}
	if bundle.InitialData["tareKind"] != "industrial" {
		t.Fatalf("tareKind default = %#v, want industrial", bundle.InitialData["tareKind"])
	}
	if bundle.InitialData["idoneita"] != "NIR" {
		t.Fatalf("idoneita default = %#v, want NIR", bundle.InitialData["idoneita"])
	}
	props, _ := bundle.Schema["properties"].(map[string]any)
	if _, has := props["weights"]; has {
		t.Fatalf("flat weigh schema must not include weights; got %#v", props)
	}
	palletProp, _ := props["palletId"].(map[string]any)
	enumIDs, _ := palletProp["enum"].([]string)
	found := false
	for _, id := range enumIDs {
		if id == loadID+".1" || id == loadID+".2" {
			found = true
		}
	}
	if !found {
		t.Fatalf("palletId enum = %#v, want unweighted pallets for %s", enumIDs, loadID)
	}
}

func assertConcreteDynamicMap(t *testing.T, mapSchema map[string]any, rowIDs []string, fullMap bool) {
	t.Helper()
	if mapSchema == nil {
		t.Fatal("map schema missing")
	}
	if _, has := mapSchema["propertyNames"]; has {
		t.Fatalf("must not stamp propertyNames; got %#v", mapSchema["propertyNames"])
	}
	if mapSchema["additionalProperties"] != false {
		t.Fatalf("additionalProperties = %#v, want false", mapSchema["additionalProperties"])
	}
	concrete, _ := mapSchema["properties"].(map[string]any)
	if len(concrete) != len(rowIDs) {
		t.Fatalf("properties = %#v, rows = %#v", concrete, rowIDs)
	}
	for _, id := range rowIDs {
		if _, ok := concrete[id].(map[string]any); !ok {
			t.Fatalf("missing concrete property %q in %#v", id, concrete)
		}
	}
	var requiredLen int
	switch req := mapSchema["required"].(type) {
	case []string:
		requiredLen = len(req)
	case []any:
		requiredLen = len(req)
	}
	if fullMap {
		if requiredLen != len(rowIDs) {
			t.Fatalf("full-map required = %#v, rows = %#v", mapSchema["required"], rowIDs)
		}
		return
	}
	if _, has := mapSchema["required"]; has {
		t.Fatalf("partial-map must not project required; got %#v", mapSchema["required"])
	}
}

func TestMarkProgressPartialMapAfterWeigh(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	loadID, lotID := seedLotReadyAfterWeigh(t, c)

	mark, err := BuildTaskFormBundle(mustActiveConfig(t, c), mustDomain(t, c), ActionableTaskRef{
		JobID: "lot_processing", TaskID: "markProgress", JobInstanceID: lotID,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if mark.TaskID != "markProgress" || mark.JobInstanceID != lotID {
		t.Fatalf("leaf form = %s, want markProgress@%s", bundleAddress(mark), lotID)
	}
	if len(mark.RowIDs) == 0 {
		t.Fatal("markProgress partial-map still projects Domain-read row ids")
	}
	progressProps, _ := mark.Schema["properties"].(map[string]any)
	progressSchema, _ := progressProps["progress"].(map[string]any)
	assertConcreteDynamicMap(t, progressSchema, mark.RowIDs, false)
	assertMarkProgressCellMapBundle(t, mark)
	_ = loadID
}

// Cell-map Tasks mount as live ConfigForm; enums stay on concrete cell schemas.
func assertMarkProgressCellMapBundle(t *testing.T, bundle *TaskFormBundle) {
	t.Helper()
	if bundle.Surface != "live" {
		t.Fatalf("surface = %q, want live", bundle.Surface)
	}
	props, _ := bundle.Schema["properties"].(map[string]any)
	progress, _ := props["progress"].(map[string]any)
	assertConcreteDynamicMap(t, progress, bundle.RowIDs, false)
	concrete, _ := progress["properties"].(map[string]any)
	propUi, _ := bundle.UiSchema["progress"].(map[string]any)
	if propUi == nil {
		t.Fatal("progress uiSchema missing")
	}
	wantEnums := []string{"partial", "done"}
	for _, id := range bundle.RowIDs {
		cell, _ := concrete[id].(map[string]any)
		rawEnum, _ := cell["enum"].([]any)
		if len(rawEnum) != 2 || rawEnum[0] != "partial" || rawEnum[1] != "done" {
			t.Fatalf("cell %q enum = %#v, want [partial done] (no leading null)", id, rawEnum)
		}
		if _, hasAnyOf := cell["anyOf"]; hasAnyOf {
			t.Fatalf("cell %q must use enum not anyOf; got %#v", id, cell)
		}
		fromSchema := schemaStringEnum(cell)
		if len(fromSchema) != len(wantEnums) {
			t.Fatalf("schema enums for %q = %#v, want %#v", id, fromSchema, wantEnums)
		}
		for i, want := range wantEnums {
			if fromSchema[i] != want {
				t.Fatalf("schema enums for %q = %#v, want %#v", id, fromSchema, wantEnums)
			}
		}
		cellUi, _ := propUi[id].(map[string]any)
		cellOpts, _ := cellUi["ui:options"].(map[string]any)
		if cellOpts == nil {
			t.Fatalf("cell %q ui:options missing", id)
		}
		if _, has := cellOpts["clearable"]; has {
			t.Fatalf("cell %q must not stamp clearable; got %#v", id, cellOpts["clearable"])
		}
		if cellOpts["placeholder"] != "–" {
			t.Fatalf("cell %q placeholder = %#v, want –", id, cellOpts["placeholder"])
		}
		shadcn, _ := cellOpts["shadcn4Select"].(map[string]any)
		if shadcn["placeholder"] != "–" {
			t.Fatalf("cell %q shadcn4Select.placeholder = %#v, want –", id, shadcn["placeholder"])
		}
		names := schemaStringList(cellOpts["enumNames"])
		if len(names) != 2 || names[0] != "Parziale" || names[1] != "Fatto" {
			t.Fatalf("cell %q enumNames = %#v, want [Parziale Fatto]", id, cellOpts["enumNames"])
		}
	}
	comps, _ := propUi["ui:components"].(map[string]any)
	if comps["objectField"] != "mapTableField" {
		t.Fatalf("ui:components = %#v, want mapTableField objectField", comps)
	}
	if _, has := propUi["additionalProperties"]; has {
		t.Fatalf("uiSchema must stamp concrete ids, not additionalProperties; got %#v", propUi["additionalProperties"])
	}
	opts, _ := propUi["ui:options"].(map[string]any)
	if opts == nil {
		t.Fatal("progress ui:options missing")
	}
	cols, _ := opts["columns"].(map[string]any)
	if cols["id"] != "Bancale" || cols["value"] != "Avanzamento" {
		t.Fatalf("columns clobbered: %#v", cols)
	}
	if _, has := opts["valueType"]; has {
		t.Fatalf("ui:options must not stamp valueType; got %#v", opts["valueType"])
	}
	if _, has := opts["progressEnums"]; has {
		t.Fatalf("ui:options must not stamp progressEnums; got %#v", opts["progressEnums"])
	}
}

func TestHandleLoadJSONOmitsBulkTaskFormBundles(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	op := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}
	truckID := commitTruckArrive(t, c)

	h := &API{
		DomainLoader: loader,
		Gate: func(w http.ResponseWriter, r *http.Request) (OperatorIdentity, bool) {
			return op, true
		},
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/org/domain?stream=pv-recovery&instance="+truckID, nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var wire map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &wire); err != nil {
		t.Fatal(err)
	}
	arr, ok := wire["taskFormBundles"].([]any)
	if !ok {
		t.Fatalf("HTTP Load missing taskFormBundles: %s", rec.Body.String())
	}
	if len(arr) != 0 {
		t.Fatalf("HTTP home Load must omit bulk taskFormBundles: %#v", arr)
	}
	if _, ok := wire["roles"].([]any); !ok {
		t.Fatalf("HTTP Load missing roles: %s", rec.Body.String())
	}
	spawn, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), op, "intake", "register", truckID)
	if err != nil || spawn == nil {
		t.Fatalf("addressed register after Load: %v", err)
	}
}

func TestCommitNextBundleNotBulk(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	all := FixtureAllRolesOp()
	truckID, _, _ := commitIntakeThroughLotsClosed(t, c)
	loaded, err := loader.Load(t.Context(), FeragameScope(), all)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.TaskFormBundles) != 0 {
		t.Fatalf("home Load must omit bulk; got %#v", addresses(loaded.TaskFormBundles))
	}
	if _, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), all, "intake", "weightCheck", truckID); err != nil {
		t.Fatalf("pre-commit addressed weightCheck: %v", err)
	}

	committed := plantCommitWeightCheck(t, c, truckID)
	if committed.Navigation != CommitNextHome && committed.Navigation != CommitNextTask {
		t.Fatalf("advance Navigation = %q", committed.Navigation)
	}
	if _, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), all, "intake", "weightCheck", truckID); err == nil {
		t.Fatal("addressed weightCheck must deny after it is done")
	}
	if _, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), all, "intake", "truckArrive", ""); err != nil {
		t.Fatalf("provisional truckArrive while canStart: %v", err)
	}

	raw, err := json.Marshal(committed)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	if _, has := wire["taskFormBundles"]; has {
		t.Fatalf("Commit JSON must omit taskFormBundles: %s", string(raw))
	}
	if wire["navigation"] == nil || wire["navigation"] == "" {
		t.Fatalf("Commit JSON navigation = %#v", wire["navigation"])
	}
	if _, has := wire["next"]; has {
		t.Fatalf("Commit JSON must not ship legacy next: %s", string(raw))
	}
}

func TestFeragameConfigCommitsWalkAdvanceAndHandoff(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	opLine := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"line"}}

	loadID, lotID := seedLotReadyAfterWeigh(t, c)

	if _, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), opLine, "intake", "truckArrive", ""); err == nil {
		t.Fatal("line viewer must not mount intake provisional truckArrive")
	}
	if _, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), opLine, "lot_processing", "weigh", ""); err == nil {
		t.Fatal("line must not canStart weigh (logistic-only)")
	}

	loaded, err := c.Commit(t.Context(), FeragameScope(), opLine, CommitRequest{
		TaskPath:      "lot_processing/markProgress",
		JobInstanceID: lotID,
		Value: map[string]any{
			"progress": map[string]any{
				loadID + ".1": "done",
				loadID + ".2": "partial",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Navigation != CommitNextStay {
		t.Fatalf("after markProgress Navigation = %q, want stay", loaded.Navigation)
	}
	if loaded.NextTaskFormBundle == nil || loaded.NextTaskFormBundle.TaskID != "markProgress" {
		t.Fatalf("stay bundle = %#v, want markProgress", loaded.NextTaskFormBundle)
	}
	if _, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), opLine, "lot_processing", "containerReg", lotID); err != nil {
		t.Fatalf("line viewer must mount active containerReg: %v", err)
	}
	lpWL, ok := worklistJobByID(loaded.Worklist, "lot_processing")
	if !ok {
		t.Fatal("missing lot_processing worklist")
	}
	inst, ok := worklistInstance(lpWL, lotID)
	if !ok || inst.Tasks["containerReg"] != TaskStatusActive {
		t.Fatalf("containerReg status = %#v, want active (logistic-only)", inst)
	}
	if inst.Tasks["markProgress"] != TaskStatusTodo {
		t.Fatalf("markProgress = %q, want todo (many + leftover rows)", inst.Tasks["markProgress"])
	}
}

func flatSchemaDefaultsProbeConfig() OrgConfig {
	return OrgConfig{
		ID:       "probe",
		Timezone: "UTC",
		Version:  "1",
		Jobs: OrderedObject{
			Keys: []string{"lot_processing"},
			Values: map[string]any{
				"lot_processing": Job{
					Repeatable: true,
					InstanceID: `"x"`,
					Label:      `"x"`,
					Tasks: []TaskConfig{
						{
							"id":    "weigh",
							"roles": []any{"logistic"},
							"schema": map[string]any{
								"type":     "object",
								"title":    "Pesa bancale",
								"required": []any{"palletId", "averagePanelWeight", "tareKind", "weight", "idoneita"},
								"properties": map[string]any{
									"palletId":           map[string]any{"type": "string", "title": "Bancale"},
									"averagePanelWeight": map[string]any{"type": "number", "exclusiveMinimum": 0, "title": "Peso medio", "default": 20},
									"tareKind": map[string]any{
										"type": "string", "title": "Tara",
										"enum": []any{"euro", "industrial", "custom"}, "default": "euro",
									},
									"customTareWeight": map[string]any{"type": "number", "exclusiveMinimum": 0},
									"weight":           map[string]any{"type": "number", "exclusiveMinimum": 0},
									"idoneita": map[string]any{
										"type": "string", "title": "IR / NIR",
										"enum": []any{"NIR", "IR"}, "default": "NIR",
									},
									"panelCount": map[string]any{"type": "number"},
								},
							},
						},
					},
				},
			},
		},
	}
}

func TestBuildTaskFormBundleFlatSeedsSchemaDefaults(t *testing.T) {
	bundle, err := BuildTaskFormBundle(flatSchemaDefaultsProbeConfig(), EmptyDomain(), ActionableTaskRef{
		JobID: "lot_processing", TaskID: "weigh",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	got := bundle.InitialData
	if got["averagePanelWeight"] != 20 {
		t.Fatalf("averagePanelWeight = %#v, want 20", got["averagePanelWeight"])
	}
	if got["tareKind"] != "euro" {
		t.Fatalf("tareKind = %#v, want euro", got["tareKind"])
	}
	if got["idoneita"] != "NIR" {
		t.Fatalf("idoneita = %#v, want NIR", got["idoneita"])
	}
	for _, key := range []string{"palletId", "weight", "customTareWeight", "panelCount"} {
		if _, has := got[key]; has {
			t.Fatalf("must not invent %q without default; got %#v", key, got)
		}
	}
}

func TestBuildTaskFormBundleFlatRequiredEnumSeedsOnlySingleton(t *testing.T) {
	cfg := OrgConfig{
		ID:       "probe",
		Timezone: "UTC",
		Version:  "1",
		Jobs: OrderedObject{
			Keys: []string{"job"},
			Values: map[string]any{
				"job": Job{
					Repeatable: true,
					InstanceID: `"x"`,
					Label:      `"x"`,
					Tasks: []TaskConfig{
						{
							"id":    "pick",
							"roles": []any{"logistic"},
							"schema": map[string]any{
								"type":     "object",
								"required": []any{"status", "kind"},
								"properties": map[string]any{
									"status": map[string]any{
										"type": "string",
										"enum": []any{"open", "closed"},
									},
									"kind": map[string]any{
										"type": "string",
										"enum": []any{"only"},
									},
									"note": map[string]any{
										"type": "string",
										"enum": []any{"a", "b"},
									},
								},
							},
						},
					},
				},
			},
		},
	}
	bundle, err := BuildTaskFormBundle(cfg, EmptyDomain(), ActionableTaskRef{
		JobID: "job", TaskID: "pick",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, has := bundle.InitialData["status"]; has {
		t.Fatalf("multi-value required enum without default must stay unset; got %#v", bundle.InitialData)
	}
	if bundle.InitialData["kind"] != "only" {
		t.Fatalf("singleton required enum = %#v, want only", bundle.InitialData)
	}
	if _, has := bundle.InitialData["note"]; has {
		t.Fatalf("optional enum without default must stay unset; got %#v", bundle.InitialData)
	}
}

func TestBuildTaskFormBundleObjectMapKeepsRowAndFormDefaults(t *testing.T) {
	cfg := OrgConfig{
		ID:       "probe",
		Timezone: "UTC",
		Version:  "1",
		Domain:   DomainConfig{Entities: map[string]EntityKindSpec{"pallet": {}}},
		Jobs: OrderedObject{
			Keys: []string{"lot_processing"},
			Values: map[string]any{
				"lot_processing": Job{
					Repeatable: true,
					InstanceID: `"x"`,
					Label:      `"x"`,
					Tasks: []TaskConfig{
						{
							"id":    "weigh",
							"roles": []any{"logistic"},
							"dynamicProperties": map[string]any{
								"weights": map[string]any{"read": "rows"},
							},
							"reads": map[string]any{
								"rows": map[string]any{"entity": "pallet", "key": "id"},
							},
							"schema": map[string]any{
								"type":     "object",
								"required": []any{"averagePanelWeight", "tareKind", "weights"},
								"properties": map[string]any{
									"averagePanelWeight": map[string]any{"type": "number", "default": 20},
									"tareKind": map[string]any{
										"type": "string", "enum": []any{"euro", "industrial"}, "default": "euro",
									},
									"weights": map[string]any{
										"type": "object",
										"additionalProperties": map[string]any{
											"type": "object",
											"properties": map[string]any{
												"tareKind": map[string]any{
													"type": "string", "enum": []any{"euro", "industrial"}, "default": "euro",
												},
												"idoneita": map[string]any{
													"type": "string", "enum": []any{"NIR", "IR"},
												},
												"weight": map[string]any{"type": "number"},
											},
										},
									},
								},
							},
							"uiSchema": map[string]any{
								"weights": map[string]any{"ui:field": "mapTable"},
							},
						},
					},
				},
			},
		},
	}
	domain := domainFromKinds(map[string]EntityMap{
		"pallet": {"P1": {}, "P2": {}},
	})
	bundle, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "lot_processing", TaskID: "weigh", JobInstanceID: "x",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if bundle.InitialData["averagePanelWeight"] != 20 || bundle.InitialData["tareKind"] != "euro" {
		t.Fatalf("form defaults = %#v", bundle.InitialData)
	}
	weights, _ := bundle.InitialData["weights"].(map[string]any)
	if len(weights) != 2 {
		t.Fatalf("row seed = %#v, want both rows", weights)
	}
	for _, id := range []string{"P1", "P2"} {
		row, _ := weights[id].(map[string]any)
		if row["tareKind"] != "euro" {
			t.Fatalf("row %s = %#v, want authored tareKind default only", id, row)
		}
		if _, has := row["idoneita"]; has {
			t.Fatalf("row %s must not invent first-enum idoneita; got %#v", id, row)
		}
	}
}

// Fail closed: form seed stays generic — no plant Task id branches.
func TestFormBundleSourceOmitsPlantTaskIDs(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	body, err := os.ReadFile(filepath.Join(filepath.Dir(thisFile), "form_bundle.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(body)
	for _, token := range []string{`"markProgress"`, `"feragame"`, `"weigh"`, `"containerReg"`} {
		if strings.Contains(src, token) {
			t.Fatalf("form_bundle.go must not hard-code plant token %s", token)
		}
	}
}

func authoredInitialDataProbeConfig(initialData any) OrgConfig {
	task := TaskConfig{
		"id":    "seedProbe",
		"roles": []any{"logistic"},
		"schema": map[string]any{
			"type":  "object",
			"title": "Seed probe",
			"properties": map[string]any{
				"note": map[string]any{"type": "string", "default": "schema-default"},
				"tag":  map[string]any{"type": "string"},
				"meta": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"source": map[string]any{"type": "string"},
						"open":   map[string]any{"type": "boolean"},
					},
				},
				"rows": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"continuesId": map[string]any{"type": "string"},
							"label":       map[string]any{"type": "string"},
							"flag":        map[string]any{"type": "boolean", "default": true},
						},
					},
				},
			},
		},
		"onSubmit": map[string]any{
			"transform": []any{
				map[string]any{
					"op":     "mint",
					"entity": "item",
					"id":     `"I1"`,
					"set": map[string]any{
						"note": "$.note",
						"tag":  "$.tag",
					},
				},
			},
		},
	}
	if initialData != nil {
		task["initialData"] = initialData
	}
	return OrgConfig{
		ID:       "seed-probe",
		Timezone: "UTC",
		Org:      "seedorg",
		Version:  "1",
		Stream:   streamForAnchor("probe", "Probe", "probe"),
		Domain:   DomainConfig{Entities: map[string]EntityKindSpec{"item": {}}},
		Catalogs: map[string]any{
			"materials": []any{
				map[string]any{"key": "glass", "label": "Glass"},
			},
		},
		Jobs: OrderedObject{
			Keys: []string{"probe"},
			Values: map[string]any{
				"probe": Job{
					Repeatable: true,
					StartLabel: "Start probe",
					InstanceID: `"P1"`,
					Label:      `"probe"`,
					Tasks:      []TaskConfig{task},
				},
			},
		},
	}
}

func TestBuildTaskFormBundleAuthoredInitialDataFromDomainAndCatalogs(t *testing.T) {
	cfg := authoredInitialDataProbeConfig(`(
  $open := $sift($domain.item, function($v){$v.open = true});
  {
    "tag": $catalogs.materials[0].key,
    "rows": $map($keys($open), function($id){(
      $facts := $lookup($open, $id);
      {"continuesId": $id, "label": $facts.label, "flag": false}
    )})
  }
)`)
	domain := domainFromKinds(map[string]EntityMap{
		"item": {
			"A": {"open": true, "label": "alpha"},
			"B": {"open": false, "label": "beta"},
			"C": {"open": true, "label": "gamma"},
		},
	})
	bundle, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "probe", TaskID: "seedProbe", JobInstanceID: "P1",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if bundle.InitialData["tag"] != "glass" {
		t.Fatalf("catalog seed tag = %#v", bundle.InitialData["tag"])
	}
	if bundle.InitialData["note"] != "schema-default" {
		t.Fatalf("schema default must fill gaps; note = %#v", bundle.InitialData["note"])
	}
	rows, _ := bundle.InitialData["rows"].([]any)
	if len(rows) != 2 {
		t.Fatalf("rows = %#v, want 2 open items", bundle.InitialData["rows"])
	}
	got := map[string]map[string]any{}
	for _, raw := range rows {
		row, _ := raw.(map[string]any)
		id, _ := row["continuesId"].(string)
		got[id] = row
	}
	for _, id := range []string{"A", "C"} {
		row := got[id]
		if row == nil || row["flag"] != false {
			t.Fatalf("row %s = %#v, want flag false", id, row)
		}
	}
	if _, has := got["B"]; has {
		t.Fatalf("closed item B must not seed; got %#v", got)
	}
}

func TestBuildTaskFormBundleOmitsBlankInitialDataExpr(t *testing.T) {
	for _, expr := range []any{nil, "", "   "} {
		cfg := authoredInitialDataProbeConfig(expr)
		bundle, err := BuildTaskFormBundle(cfg, EmptyDomain(), ActionableTaskRef{
			JobID: "probe", TaskID: "seedProbe",
		}, "")
		if err != nil {
			t.Fatalf("expr=%#v: %v", expr, err)
		}
		if bundle.InitialData["note"] != "schema-default" {
			t.Fatalf("expr=%#v note = %#v", expr, bundle.InitialData["note"])
		}
		if _, has := bundle.InitialData["rows"]; has {
			t.Fatalf("expr=%#v must not invent rows; got %#v", expr, bundle.InitialData)
		}
		if _, has := bundle.InitialData["meta"]; has {
			t.Fatalf("expr=%#v must not invent meta; got %#v", expr, bundle.InitialData)
		}
	}
}

func TestBuildTaskFormBundleInitialDataRejectsNonObject(t *testing.T) {
	cfg := authoredInitialDataProbeConfig(`["not", "an", "object"]`)
	_, err := BuildTaskFormBundle(cfg, EmptyDomain(), ActionableTaskRef{
		JobID: "probe", TaskID: "seedProbe",
	}, "")
	if err == nil {
		t.Fatal("expected initialData non-object error")
	}
}

func TestLoadTaskBundleAuthoredInitialDataEndToEnd(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	cfg := authoredInitialDataProbeConfig(`(
  $facts := $lookup($domain.item, "X1");
  {
    "tag": $catalogs.materials[0].key,
    "rows": [{"continuesId": "X1", "label": $facts.label, "flag": false}],
    "meta": {"source": $facts.label, "open": $facts.open}
  }
)`)
	if err := configs.Put(t.Context(), Scope{Org: "seedorg", Stream: "probe"}, "1", cfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), Scope{Org: "seedorg", Stream: "probe"}, "1"); err != nil {
		t.Fatal(err)
	}
	domain := domainFromKinds(map[string]EntityMap{
		"item": {
			"X1": {"label": "from-domain", "open": true},
		},
	})
	if err := domains.Put(t.Context(), Scope{Org: "seedorg", Stream: "probe"}, domain); err != nil {
		t.Fatal(err)
	}
	loader := &DomainLoader{Domains: domains, Configs: configs}
	op := OperatorIdentity{UserID: "bo", Org: "seedorg", Roles: []string{"logistic"}}
	bundle, err := loader.LoadTaskBundle(t.Context(), Scope{Org: "seedorg", Stream: "probe"}, op, "probe", "seedProbe", "")
	if err != nil {
		t.Fatal(err)
	}
	if bundle.InitialData["tag"] != "glass" {
		t.Fatalf("Load seed tag = %#v", bundle.InitialData["tag"])
	}
	rows, _ := bundle.InitialData["rows"].([]any)
	if len(rows) != 1 {
		t.Fatalf("Load seed rows = %#v", bundle.InitialData["rows"])
	}
	row, _ := rows[0].(map[string]any)
	if row["continuesId"] != "X1" || row["flag"] != false {
		t.Fatalf("Load seed row = %#v", row)
	}
	meta, _ := bundle.InitialData["meta"].(map[string]any)
	if meta["source"] != "from-domain" || meta["open"] != true {
		t.Fatalf("Load seed object meta = %#v", bundle.InitialData["meta"])
	}
	if bundle.InitialData["note"] != "schema-default" {
		t.Fatalf("Load schema default note = %#v", bundle.InitialData["note"])
	}
}

// Authored initialData is Load-only: Commit still applies client Value on the same Task.
func TestCommitAuthoredInitialDataTaskUsesClientValue(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	cfg := authoredInitialDataProbeConfig(`{
  "tag": "seed-tag",
  "note": "seed-note",
  "meta": {"source": "seed", "open": true}
}`)
	if err := configs.Put(t.Context(), Scope{Org: "seedorg", Stream: "probe"}, "1", cfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), Scope{Org: "seedorg", Stream: "probe"}, "1"); err != nil {
		t.Fatal(err)
	}
	if err := domains.Put(t.Context(), Scope{Org: "seedorg", Stream: "probe"}, EmptyDomain()); err != nil {
		t.Fatal(err)
	}
	loader := &DomainLoader{Domains: domains, Configs: configs}
	op := OperatorIdentity{UserID: "bo", Org: "seedorg", Roles: []string{"logistic"}}
	bundle, err := loader.LoadTaskBundle(t.Context(), Scope{Org: "seedorg", Stream: "probe"}, op, "probe", "seedProbe", "")
	if err != nil {
		t.Fatal(err)
	}
	if bundle.InitialData["tag"] != "seed-tag" || bundle.InitialData["note"] != "seed-note" {
		t.Fatalf("Load seed = %#v", bundle.InitialData)
	}

	c := &TaskCommitter{
		Domains:    domains,
		Configs:    configs,
		Authorizer: AllowAllAuthorizer{},
	}
	result, err := c.Commit(t.Context(), Scope{Org: "seedorg", Stream: "probe"}, op, CommitRequest{
		TaskPath: "probe/seedProbe",
		Value:    map[string]any{"note": "from-client", "tag": "client-tag"},
		Mint:     startingNewMint(),
	})
	if err != nil {
		t.Fatal(err)
	}
	item := result.Domain.Kind("item")["I1"]
	if item["note"] != "from-client" || item["tag"] != "client-tag" {
		t.Fatalf("Commit must use client Value, not Load seed; item = %#v", item)
	}
}

func TestBuildTaskFormBundleCellMapDoesNotInventCells(t *testing.T) {
	cfg := OrgConfig{
		ID:       "probe",
		Timezone: "UTC",
		Version:  "1",
		Domain:   DomainConfig{Entities: map[string]EntityKindSpec{"pallet": {}}},
		Jobs: OrderedObject{
			Keys: []string{"lot_processing"},
			Values: map[string]any{
				"lot_processing": Job{
					Repeatable: true,
					InstanceID: `"x"`,
					Label:      `"x"`,
					Tasks: []TaskConfig{
						{
							"id":    "markProgress",
							"roles": []any{"line"},
							"dynamicProperties": map[string]any{
								"progress": map[string]any{"read": "rows"},
							},
							"reads": map[string]any{
								"rows": map[string]any{"entity": "pallet", "key": "id"},
							},
							"schema": map[string]any{
								"type": "object",
								"properties": map[string]any{
									"note": map[string]any{"type": "string", "default": "ready"},
									"progress": map[string]any{
										"type": "object",
										"additionalProperties": map[string]any{
											"type": "string",
											"enum": []any{"partial", "done"},
										},
									},
								},
							},
							"uiSchema": map[string]any{
								"progress": map[string]any{"ui:field": "mapTable"},
							},
						},
					},
				},
			},
		},
	}
	domain := domainFromKinds(map[string]EntityMap{
		"pallet": {"P1": {}, "P2": {"progress": "partial"}},
	})
	bundle, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "lot_processing", TaskID: "markProgress", JobInstanceID: "x",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if bundle.InitialData["note"] != "ready" {
		t.Fatalf("cell-map form default = %#v", bundle.InitialData["note"])
	}
	progress, _ := bundle.InitialData["progress"].(map[string]any)
	if len(progress) != 1 || progress["P2"] != "partial" {
		t.Fatalf("cell seed = %#v, want only existing P2=partial", progress)
	}
}

// Provisional weigh reads are seed-scoped (lotId = $instance.id); stream alone
// does not populate palletId enum after dual-branch Domain law was dropped.
func TestBuildTaskFormBundleProvisionalWeighNeedsSeedScope(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID, loadID, domain := commitIntakeThroughLotsClosed(t, c)
	cfg := mustActiveConfig(t, c)
	wantPallet := loadID + ".1"

	palletEnum := func(b *TaskFormBundle) []string {
		t.Helper()
		props, _ := b.Schema["properties"].(map[string]any)
		prop, _ := props["palletId"].(map[string]any)
		if prop == nil {
			return nil
		}
		switch e := prop["enum"].(type) {
		case []string:
			return e
		case []any:
			return schemaStringList(e)
		default:
			return nil
		}
	}

	seeded, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "lot_processing", TaskID: "weigh", JobInstanceID: "",
		StreamInstanceID: truckID,
		Seed:             map[string]string{"lotId": loadID},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if enums := palletEnum(seeded); !stringInList(wantPallet, enums) {
		t.Fatalf("seeded palletId enum = %#v, want %q", enums, wantPallet)
	}

	streamOnly, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "lot_processing", TaskID: "weigh", JobInstanceID: "",
		StreamInstanceID: truckID,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if enums := palletEnum(streamOnly); len(enums) != 0 {
		t.Fatalf("stream-only (no seed) palletId enum = %#v, want empty", enums)
	}

	unbound, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "lot_processing", TaskID: "weigh", JobInstanceID: "",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if enums := palletEnum(unbound); len(enums) != 0 {
		t.Fatalf("unbound palletId enum = %#v, want empty", enums)
	}

	loaded, err := loader.LoadTaskBundleForStreamInstance(
		t.Context(), FeragameScope(), FixtureAllRolesOp(),
		"lot_processing", "weigh", "", truckID,
	)
	if err != nil {
		t.Fatal(err)
	}
	if enums := palletEnum(loaded); len(enums) != 0 {
		t.Fatalf("LoadTaskBundleForStreamInstance without seed palletId enum = %#v, want empty", enums)
	}
}

// seed.lotId on a provisional weigh must scope palletId enum to that lot (not all truck startables).
func TestBuildTaskFormBundleProvisionalWeighSeedScopesPalletEnum(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID, load1, load2 := plantIntakeTwoLots(t, c)
	cfg := mustActiveConfig(t, c)
	domain := mustDomain(t, c)

	palletEnum := func(b *TaskFormBundle) []string {
		t.Helper()
		props, _ := b.Schema["properties"].(map[string]any)
		prop, _ := props["palletId"].(map[string]any)
		if prop == nil {
			return nil
		}
		switch e := prop["enum"].(type) {
		case []string:
			return e
		case []any:
			return schemaStringList(e)
		default:
			return nil
		}
	}

	seeded, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "lot_processing", TaskID: "weigh", JobInstanceID: "",
		StreamInstanceID: truckID,
		Seed:             map[string]string{"lotId": load1},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	enums := palletEnum(seeded)
	want1 := load1 + ".1"
	want2 := load1 + ".2"
	other := load2 + ".1"
	if !stringInList(want1, enums) || !stringInList(want2, enums) {
		t.Fatalf("seeded enum = %#v, want %s and %s", enums, want1, want2)
	}
	if stringInList(other, enums) {
		t.Fatalf("seeded enum = %#v must not include other lot pallet %s", enums, other)
	}
	if seeded.JobInstanceID != "" {
		t.Fatalf("wire jobInstanceId = %q, want empty provisional", seeded.JobInstanceID)
	}
	if seeded.ProjectionSeedScopeID != load1 {
		t.Fatalf("projectionSeedScopeId = %q, want seed lot %q", seeded.ProjectionSeedScopeID, load1)
	}
	inst, _ := seeded.Bindings["instance"].(map[string]any)
	if inst["id"] != load1 {
		t.Fatalf("bindings.instance.id = %#v, want seed-scoped %q", inst["id"], load1)
	}

	unseeded, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "lot_processing", TaskID: "weigh", JobInstanceID: "",
		StreamInstanceID: truckID,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	// reads are seed-scoped (lotId = $instance.id); no dual unbound truck-wide branch.
	wide := palletEnum(unseeded)
	if len(wide) != 0 {
		t.Fatalf("unseeded enum = %#v, want empty without projection seed scope", wide)
	}
	if unseeded.ProjectionSeedScopeID != "" {
		t.Fatalf("unseeded projectionSeedScopeId = %q, want empty", unseeded.ProjectionSeedScopeID)
	}
}

func TestTaskFormBundleShipsPeekedNextForChrome(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID := plantCommitArrive(t, c)
	plantCommitRegister(t, c, truckID, registerLotValue())

	bundle, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), adminOp(), "intake", "register", truckID)
	if err != nil {
		t.Fatal(err)
	}
	// Seeded draft has no client; peek uses a fresh bucket (not CO's counter) → next 1.
	if got := bundle.Numbering["lot"]; got != 1 || len(bundle.Numbering) != 1 {
		t.Fatalf("numbering = %#v, want only lot→1 from the seeded draft peek", bundle.Numbering)
	}

	weightCheck, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), adminOp(), "intake", "weightCheck", truckID)
	if err != nil {
		t.Fatal(err)
	}
	if weightCheck.Numbering != nil {
		t.Fatalf("a Task with no $next must not carry numbering: %#v", weightCheck.Numbering)
	}
	raw, err := json.Marshal(weightCheck)
	if err != nil || strings.Contains(string(raw), `"numbering"`) {
		t.Fatalf("bundle JSON = %s err=%v, want numbering omitted", raw, err)
	}

	// Empty peeks with $next chrome still serialize the numbering key (omit vs empty).
	emptyNext := &TaskFormBundle{
		JobID: "intake", TaskID: "register", Surface: "live",
		Schema: map[string]any{}, UiSchema: map[string]any{}, InitialData: map[string]any{},
		Chrome: []ChromeRule{}, ChromeFieldIDs: []string{}, SealFieldIDs: []string{},
		Bindings: map[string]any{}, Numbering: map[string]int64{},
	}
	emptyRaw, err := json.Marshal(emptyNext)
	if err != nil || !strings.Contains(string(emptyRaw), `"numbering":{}`) {
		t.Fatalf("empty numbering JSON = %s err=%v, want \"numbering\":{}", emptyRaw, err)
	}
}

func TestTaskFormBundleNumberingPeeksEmptyDomain(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := BuildTaskFormBundle(cfg, EmptyDomain(), ActionableTaskRef{JobID: "intake", TaskID: "register", JobInstanceID: "261029-1"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := bundle.Numbering["lot"]; got != 1 || len(bundle.Numbering) != 1 {
		t.Fatalf("numbering = %#v, want lot→1 on an empty Domain", bundle.Numbering)
	}
	raw, err := json.Marshal(bundle.Numbering)
	if err != nil || string(raw) != `{"lot":1}` {
		t.Fatalf("numbering JSON = %s err=%v, want {\"lot\":1}", raw, err)
	}
}

func TestHandleTaskFormNumberingRePeeksDraft(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	// Align Commit plant day with Load/peek wall clock (harness default Now is fixed).
	c.Now = time.Now
	truckID := plantCommitArrive(t, c)
	plantCommitRegister(t, c, truckID, registerLotValue())

	h := &API{
		DomainLoader: loader,
		Gate: func(w http.ResponseWriter, r *http.Request) (OperatorIdentity, bool) {
			return adminOp(), true
		},
	}
	url := "/api/org/task-form/numbering?stream=pv-recovery&jobId=intake&taskId=register&instance=" + truckID

	post := func(draft map[string]any) map[string]int64 {
		t.Helper()
		body, err := json.Marshal(taskFormNumberingBody{Draft: draft})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, url, strings.NewReader(string(body)))
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		var got taskFormNumberingResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got.Numbering
	}

	// Prior CO register reserved CO/<today>; empty draft peeks a different bucket → 1.
	if got := post(map[string]any{}); got["lot"] != 1 {
		t.Fatalf("empty draft numbering = %#v, want lot→1", got)
	}
	if got := post(map[string]any{"client": "CO"}); got["lot"] != 2 {
		t.Fatalf("client CO numbering = %#v, want lot→2 (after one CO mint)", got)
	}
	if got := post(map[string]any{"client": "DA"}); got["lot"] != 1 {
		t.Fatalf("client DA numbering = %#v, want lot→1", got)
	}

	// weightCheck has no $next → numbering key omitted (not empty object).
	wcURL := "/api/org/task-form/numbering?stream=pv-recovery&jobId=intake&taskId=weightCheck&instance=" + truckID
	wcRec := httptest.NewRecorder()
	wcReq := httptest.NewRequest(http.MethodPost, wcURL, strings.NewReader(`{"draft":{}}`))
	h.ServeHTTP(wcRec, wcReq)
	if wcRec.Code != http.StatusOK {
		t.Fatalf("weightCheck numbering status = %d body=%s", wcRec.Code, wcRec.Body.String())
	}
	if strings.Contains(wcRec.Body.String(), `"numbering"`) {
		t.Fatalf("weightCheck numbering JSON = %s, want numbering omitted", wcRec.Body.String())
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET numbering status = %d, want 405", rec.Code)
	}
}

func TestBuildTaskFormBundleScopeOptions(t *testing.T) {
	cfg := flatSchemaDefaultsProbeConfig()
	cfg.Catalogs = map[string]any{
		"materials": []any{
			map[string]any{"key": "glass", "label": "Glass", "color": "cyan"},
			map[string]any{"key": "plastic", "label": "Plastic", "color": "notAPalette"},
			map[string]any{"key": "alu", "label": "Aluminium", "color": "teal"},
			map[string]any{"key": "paper", "label": "Paper"},
		},
	}
	ref := ActionableTaskRef{JobID: "lot_processing", TaskID: "weigh"}

	unscoped, err := BuildTaskFormBundle(cfg, EmptyDomain(), ref, "")
	if err != nil {
		t.Fatal(err)
	}
	if unscoped.Scope != nil {
		t.Fatalf("scope without authored scope = %#v", unscoped.Scope)
	}
	raw, err := json.Marshal(unscoped)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"scope"`) {
		t.Fatalf("scope must be omitted from wire: %s", raw)
	}

	job, _ := AsJob(cfg.Jobs.Values["lot_processing"])
	job.Tasks[0]["scope"] = map[string]any{"field": "tareKind", "from": "materials"}
	bundle, err := BuildTaskFormBundle(cfg, EmptyDomain(), ref, "")
	if err != nil {
		t.Fatal(err)
	}
	raw, err = json.Marshal(bundle.Scope)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"field":"tareKind","options":[` +
		`{"key":"glass","label":"Glass","palette":"cyan"},` +
		`{"key":"plastic","label":"Plastic"},` +
		`{"key":"alu","label":"Aluminium","palette":"teal"},` +
		`{"key":"paper","label":"Paper"}]}`
	if string(raw) != want {
		t.Fatalf("scope wire =\n%s\nwant\n%s", raw, want)
	}

	delete(cfg.Catalogs, "materials")
	if _, err := BuildTaskFormBundle(cfg, EmptyDomain(), ref, ""); err == nil || !strings.Contains(err.Error(), "scope") {
		t.Fatalf("unresolvable scope catalog err = %v", err)
	}
}

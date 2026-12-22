package org

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func fileFormBundle(t *testing.T, cfg OrgConfig, maxBytes int64) (schema, ui map[string]any) {
	t.Helper()
	bundle, err := BuildTaskFormBundleWith(t.Context(), cfg, Domain{}, ActionableTaskRef{JobID: "job", TaskID: "inspect"}, "", BundleDeps{MaxFileBytes: maxBytes})
	if err != nil {
		t.Fatal(err)
	}
	return cloneMapJSON(bundle.Schema), cloneMapJSON(bundle.UiSchema)
}

func nodeAt(t *testing.T, root map[string]any, path string) map[string]any {
	t.Helper()
	for key := range strings.SplitSeq(path, "/") {
		next, ok := root[key].(map[string]any)
		if !ok {
			t.Fatalf("%s: no %q in %v", path, key, root)
		}
		root = next
	}
	return root
}

func TestFileFieldsInTheCompiledForm(t *testing.T) {
	cfg := fileFieldsConfig(t)
	schema, ui := fileFormBundle(t, cfg, 5<<20)
	for _, tc := range []struct {
		schema, ui, title string
		upload            map[string]any
	}{
		{"photo", "photo", "Photo", map[string]any{"field": "photo", "many": false, "accept": []any{"image/*", "application/pdf"}}},
		{"reports", "reports", "Reports", map[string]any{"field": "reports", "many": true, "max": 2.0}},
		{"site/properties/plan", "site/plan", "Plan", map[string]any{"field": "site.plan", "many": false}},
		{"panels/items/properties/thermography", "panels/items/thermography", "Thermography", map[string]any{"field": "panels[].thermography", "many": false, "accept": []any{"image/jpeg"}}},
		{"panels/items/properties/reports", "panels/items/reports", "Panel reports", map[string]any{"field": "panels[].reports", "many": true, "accept": []any{"application/pdf"}}},
	} {
		field := nodeAt(t, schema, "properties/"+tc.schema)
		value, wantType := field, "object"
		if tc.upload["many"] == true {
			value, wantType = nodeAt(t, field, "items"), "array"
		}
		if field["type"] != wantType || value["type"] != "object" || !reflect.DeepEqual(value["required"], []any{"fileId"}) {
			t.Errorf("%s: schema = %v", tc.schema, field)
		}
		if field["title"] != tc.title {
			t.Errorf("%s: title = %v", tc.schema, field["title"])
		}
		raw, _ := json.Marshal(field)
		if strings.Contains(string(raw), "format") || strings.Contains(string(raw), "accept") {
			t.Errorf("%s: %s keeps the authored file keywords", tc.schema, raw)
		}
		node := nodeAt(t, ui, tc.ui)
		tc.upload["maxBytes"] = float64(5 << 20)
		if got := nodeAt(t, node, "ui:options")["fileUpload"]; !reflect.DeepEqual(got, tc.upload) {
			t.Errorf("%s: options = %v, want %v", tc.ui, got, tc.upload)
		}
		if got := nodeAt(t, node, "ui:components"); !reflect.DeepEqual(got, map[string]any{"anyOfField": "fileUploadField"}) {
			t.Errorf("%s: components = %v", tc.ui, got)
		}
		if raw, _ := json.Marshal(node); strings.Contains(strings.ToLower(string(raw)), "placeholder") {
			t.Errorf("%s: a file has no placeholder: %s", tc.ui, raw)
		}
	}
	if got := nodeAt(t, schema, "properties/reports"); got["minItems"] != 1.0 || got["maxItems"] != 2.0 {
		t.Errorf("reports lost its counts: %v", got)
	}
	if raw, _ := json.Marshal(nodeAt(t, ui, "note")); !strings.Contains(string(raw), "placeholder") {
		t.Errorf("the text field beside the files lost its placeholder: %s", raw)
	}

	authored, _ := json.Marshal(cfg)
	fresh, _ := json.Marshal(fileFieldsConfig(t))
	if string(authored) != string(fresh) {
		t.Error("compiling a form changed the Config")
	}
}

func TestFileFieldKeepsItsAuthoredUi(t *testing.T) {
	cfg := fileFieldsConfig(t)
	job, _ := AsJob(cfg.Jobs.Values["job"])
	task, _ := TaskByID(job.Tasks, "inspect")
	task["uiSchema"] = map[string]any{"photo": map[string]any{"ui:options": map[string]any{"help": "The whole panel", "layoutSpan": "full"}}}
	_, ui := fileFormBundle(t, cfg, 0)
	opts := nodeAt(t, ui, "photo/ui:options")
	if opts["help"] != "The whole panel" {
		t.Errorf("options = %v", opts)
	}
	if upload := nodeAt(t, opts, "fileUpload"); upload["maxBytes"] != nil {
		t.Errorf("no limit is known, yet options = %v", upload)
	}
}

func TestTheLoadedFormCarriesTheUploadLimit(t *testing.T) {
	h := newFileHarness(t)
	loader := &DomainLoader{Domains: h.domains, Configs: h.committer.Configs, MaxFileBytes: fileTestLimit}
	instance := h.open("A")
	loaded, err := loader.loadTaskBundle(t.Context(), fileScope, fileInspect, "job", "inspect", instance, instance)
	if err != nil {
		t.Fatal(err)
	}
	photo := h.upload(fileInspect, "inspect", instance, "photo", "a.png", pngHead)
	res, err := h.commit(fileInspect, "inspect", instance, map[string]any{"photo": photo})
	if err != nil {
		t.Fatal(err)
	}
	for name, bundle := range map[string]*TaskFormBundle{"loaded": loaded, "after a Commit": res.NextTaskFormBundle} {
		if bundle == nil {
			t.Fatalf("%s: no form", name)
		}
		if got := nodeAt(t, cloneMapJSON(bundle.UiSchema), "photo/ui:options/fileUpload")["maxBytes"]; got != float64(fileTestLimit) {
			t.Errorf("%s: maxBytes = %v", name, got)
		}
	}
}

func TestInitialDataNeverFillsAFileField(t *testing.T) {
	cfg := fileFieldsConfig(t)
	job, _ := AsJob(cfg.Jobs.Values["job"])
	task, _ := TaskByID(job.Tasks, "inspect")
	file := map[string]any{"fileId": "f1", "name": "a.pdf"}
	domain := Domain{Entities: map[string]EntityMap{"job": {"J": {"id": "J", "photo": file, "list": []any{file, file}}}}}
	build := func(initialData string) map[string]any {
		t.Helper()
		task["initialData"] = initialData
		bundle, err := BuildTaskFormBundleWith(t.Context(), cfg, domain, ActionableTaskRef{JobID: "job", TaskID: "inspect", JobInstanceID: "J", StreamInstanceID: "J"}, "", BundleDeps{})
		if err != nil {
			t.Fatal(err)
		}
		return cloneMapJSON(bundle.InitialData)
	}
	got := build(`{
		"note": "n", "photo": $domain.job.J.photo, "reports": $domain.job.J.list, "site": {"plan": $domain.job.J.photo, "x": 1},
		"panels": [{"panelId": "P", "reports": $domain.job.J.list}, {"panelId": "Q", "thermography": $domain.job.J.photo}]
	}`)
	want := map[string]any{
		"note": "n", "site": map[string]any{"x": 1.0},
		"panels": []any{map[string]any{"panelId": "P"}, map[string]any{"panelId": "Q"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("initialData = %v, want %v", got, want)
	}
	// JSONata gives a list of one row as that row.
	got = build(`{"panels": $domain.job.J.{"panelId": id, "thermography": photo}}`)
	if raw, _ := json.Marshal(got); strings.Contains(string(raw), "f1") || !strings.Contains(string(raw), `"panelId":"J"`) {
		t.Errorf("one row = %s", raw)
	}
	if kept := domain.Entities["job"]["J"]["photo"]; !reflect.DeepEqual(kept, file) {
		t.Errorf("the entity lost its photo: %v", kept)
	}
}

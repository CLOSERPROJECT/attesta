package org

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestTaskChromePaintNilWithoutServerRules(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := BuildTaskFormBundle(cfg, EmptyDomain(), ActionableTaskRef{JobID: "intake", TaskID: "register"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Chrome) == 0 {
		t.Fatal("register must carry readonly chrome")
	}
	for _, c := range bundle.Chrome {
		if c.Kind != chromeKindReadonly {
			t.Fatalf("chrome %q kind = %q, want only readonly", c.ID, c.Kind)
		}
	}
	if _, has := bundle.Bindings["chromeDisplay"]; has {
		t.Fatalf("chromeDisplay present without server-painted rules: %#v", bundle.Bindings["chromeDisplay"])
	}
	tc := taskChrome{cfg: cfg, rules: bundle.Chrome}
	if got, err := tc.paint(context.Background(), chromeSubject{bindings: map[string]any{}}); err != nil || got != nil {
		t.Fatalf("paint = %#v err=%v, want nil", got, err)
	}
}

func TestNumberingForTaskDraftMatchesBundle(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	domain := EmptyDomain()
	setCounter(&domain, "lot", "CO/2026-10-29", 2)
	bundle, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{JobID: "intake", TaskID: "register"}, "")
	if err != nil {
		t.Fatal(err)
	}
	day, _ := bundle.Bindings["today"].(string)
	got, err := NumberingForTaskDraft(cfg, domain, "intake", "register", bundle.InitialData, day)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Numbering == nil || !reflect.DeepEqual(got, bundle.Numbering) {
		t.Fatalf("NumberingForTaskDraft = %#v, bundle.Numbering = %#v", got, bundle.Numbering)
	}
}

func withTaskChrome(t *testing.T, cfg OrgConfig, jobID, taskID, id string, entry map[string]any) OrgConfig {
	t.Helper()
	jobVal, _ := cfg.Jobs.Get(jobID)
	job, _ := AsJob(jobVal)
	tasks := append([]TaskConfig{}, job.Tasks...)
	for i, task := range tasks {
		if task["id"] != taskID {
			continue
		}
		next := TaskConfig(cloneMapJSON(task))
		chrome, _ := next["chrome"].(map[string]any)
		if chrome == nil {
			chrome = map[string]any{}
		}
		chrome[id] = entry
		next["chrome"] = chrome
		tasks[i] = next
		job.Tasks = tasks
		cfg.Jobs.Set(jobID, job)
		return cfg
	}
	t.Fatalf("task %s/%s not found", jobID, taskID)
	return cfg
}

func measuresDisplayRows(t *testing.T, cfg OrgConfig, d Domain, ref ActionableTaskRef, id string) (map[string]any, [][2]any) {
	t.Helper()
	bundle, err := BuildTaskFormBundle(cfg, d, ref, "it")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	bindings, _ := wire["bindings"].(map[string]any)
	chromeDisplay, _ := bindings["chromeDisplay"].(map[string]any)
	display, _ := chromeDisplay[id].(map[string]any)
	if display == nil {
		t.Fatalf("chromeDisplay[%q] missing: %#v", id, chromeDisplay)
	}
	var rows [][2]any
	for _, r := range display["rows"].([]any) {
		row, _ := r.(map[string]any)
		rows = append(rows, [2]any{row["label"], row["value"]})
	}
	return wire, rows
}

func TestMeasuresChromeCloseLot(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	cfg = withTaskChrome(t, cfg, "lot_processing", "closeLot", "figures", map[string]any{
		"kind": "measures", "title": "Cifre",
		"show": []any{"netto", "bancali / palletCount", "recuperato", "resa"},
	})
	d := domainFromKinds(map[string]EntityMap{
		"truck": {"T1": {"truckWeight": 1000.0, "lastScaleReading": 200.0}},
		"lot": {
			"L1": {"netWeight": 200.0, "truckId": "T1", "status": "open", "palletCount": 2.0},
		},
		"pallet": {
			"P1": {"lotId": "L1", "weight": 125.0, "progress": "done"},
			"P2": {"lotId": "L1", "weight": 100.0, "progress": "done"},
		},
		"container": {
			"C1": {"sourceLotId": "L1", "material": "plastica", "weight": 50.0},
			"C2": {"sourceLotId": "L1", "material": "plastica", "weight": 20.0},
			"C3": {"sourceLotId": "L1", "material": "alluminio", "weight": 100.0},
		},
	})
	wire, rows := measuresDisplayRows(t, cfg, d, ActionableTaskRef{
		JobID: "lot_processing", TaskID: "closeLot", JobInstanceID: "L1",
	}, "figures")
	want := [][2]any{
		{"Netto", "200 kg"},
		{"bancali", "2/2"},
		{"Recuperato", "170 kg"},
		{"Plastica", "70 kg"},
		{"Alluminio", "100 kg"},
		{"Non recuperato", "30 kg"},
		{"Resa", "85%"},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("rows = %#v, want %#v", rows, want)
	}

	var rule map[string]any
	for _, c := range wire["chrome"].([]any) {
		if r, _ := c.(map[string]any); r["id"] == "figures" {
			rule = r
		}
	}
	if rule == nil || rule["kind"] != "measures" {
		t.Fatalf("wire chrome rule = %#v, want kind measures", rule)
	}
	if _, has := rule["show"]; has {
		t.Fatalf("show leaked onto the wire: %#v", rule)
	}
	uiSchema, _ := wire["uiSchema"].(map[string]any)
	figures, _ := uiSchema["figures"].(map[string]any)
	if opts, _ := figures["ui:components"].(map[string]any); opts["stringField"] != "dataReportField" {
		t.Fatalf("figures ui:components = %#v, want dataReportField", figures["ui:components"])
	}
}

func TestMeasuresChromeAnchorSumsMembers(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	cfg = withTaskChrome(t, cfg, "intake", "weightCheck", "figures", map[string]any{
		"kind": "measures", "show": []any{"netto"},
	})
	_, rows := measuresDisplayRows(t, cfg, dataReportProbeDomain(), ActionableTaskRef{
		JobID: "intake", TaskID: "weightCheck", JobInstanceID: "T1",
	}, "figures")
	if want := [][2]any{{"Netto", "800 kg"}}; !reflect.DeepEqual(rows, want) {
		t.Fatalf("rows = %#v, want %#v", rows, want)
	}
}

func TestMeasuresChromeNoInstance(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	cfg = withTaskChrome(t, cfg, "lot_processing", "closeLot", "figures", map[string]any{
		"kind": "measures", "show": []any{"netto", "bancali / palletCount", "resa"},
	})
	_, rows := measuresDisplayRows(t, cfg, EmptyDomain(), ActionableTaskRef{
		JobID: "lot_processing", TaskID: "closeLot",
	}, "figures")
	want := [][2]any{{"Netto", "—"}, {"bancali", "—"}, {"Resa", "—"}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("rows = %#v, want %#v", rows, want)
	}
}

func TestValidateTaskChrome(t *testing.T) {
	cases := []struct {
		name    string
		entry   map[string]any
		offRoot bool
		wantErr string
	}{
		{"unknown kind", map[string]any{"kind": "measure", "show": []any{"netto"}}, false, `kind "measure"`},
		{"empty show", map[string]any{"kind": "measures"}, false, "show is required"},
		{"unknown key", map[string]any{"kind": "measures", "show": []any{"nope"}}, false, `"nope" is not a stream.measures key`},
		{"ratio operand", map[string]any{"kind": "measures", "show": []any{"resa / netto"}}, false, "must not be a ratio measure"},
		{"job without a path to the root", map[string]any{"kind": "measures", "show": []any{"netto"}}, true, "has no path to measure root"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := LoadFeragameConfigFixture()
			if err != nil {
				t.Fatal(err)
			}
			job, task := "lot_processing", "closeLot"
			if tc.offRoot {
				job, task = "offRoot", "t"
				cfg.Jobs.Set(job, Job{Tasks: []TaskConfig{{"id": task, "roles": []any{"administration"}}}})
			}
			cfg = withTaskChrome(t, cfg, job, task, "figures", tc.entry)
			err = ValidateOrgConfig(cfg)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("ValidateOrgConfig = %v, want error containing %q", err, tc.wantErr)
			}
		})
	}
}

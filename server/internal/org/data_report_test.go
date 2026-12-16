package org

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"
)

//go:embed fixtures/parked-loaded-extracted.yaml
var parkedLoadedExtractedYAML []byte

func configWithParkedLoadedExtracted(t *testing.T) OrgConfig {
	t.Helper()
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	var task map[string]any
	if err := yaml.Unmarshal(parkedLoadedExtractedYAML, &task); err != nil {
		t.Fatal(err)
	}
	if task["id"] != "loadedExtracted" {
		t.Fatalf("parked task id = %#v", task["id"])
	}
	lpVal, _ := cfg.Jobs.Get("lot_processing")
	lp, _ := AsJob(lpVal)
	lp.Tasks = append(append([]TaskConfig{}, lp.Tasks...), TaskConfig(task))
	cfg.Jobs.Set("lot_processing", lp)
	return cfg
}

func dataReportProbeDomain() Domain {
	d := domainFromKinds(map[string]EntityMap{
		"truck": {
			"T1": {"workingDayId": "2026-10-19", "truckWeight": 1000.0, "lastScaleReading": 200.0},
		},
		"lot": {
			"L1": {"netWeight": 500.0, "truckId": "T1", "client": "NO"},
			"L2": {"netWeight": 300.0, "truckId": "T1", "client": "CO"},
		},
		"pallet": {
			"P1": {"lotId": "L1", "weight": 125.0, "tareKind": "euro", "progress": "done"},
			"P2": {"lotId": "L1", "weight": 100.0, "tareKind": "euro", "progress": "partial"},
		},
		"container": {
			"C1": {
				"sourceLotId": "L1", "material": "plastica", "weight": 50.0,
				"secondarySourceLotId": "L2",
			},
			"C2": {"sourceLotId": "L1", "material": "plastica", "weight": 20.0},
			"C3": {"sourceLotId": "L1", "material": "alluminio", "weight": 30.0},
			"C4": {"sourceLotId": "L1", "material": "mystery", "weight": 5.0},
		},
	})
	return d
}

func TestBuildTaskFormBundleDataReportChromeDisplay(t *testing.T) {
	cfg := configWithParkedLoadedExtracted(t)
	bundle, err := BuildTaskFormBundle(cfg, dataReportProbeDomain(), ActionableTaskRef{
		JobID: "lot_processing", TaskID: "loadedExtracted", JobInstanceID: "1st",
	})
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

	chrome, _ := wire["chrome"].([]any)
	if len(chrome) != 1 {
		t.Fatalf("chrome = %#v", chrome)
	}
	rule, _ := chrome[0].(map[string]any)
	if rule["id"] != "resultsReport" || rule["kind"] != "dataReport" {
		t.Fatalf("chrome rule = %#v", rule)
	}
	if rule["title"] != "Risultati finali" {
		t.Fatalf("title = %#v", rule["title"])
	}
	expr, _ := rule["expr"].(string)
	if expr == "" {
		t.Fatal("fixture dataReport missing expr")
	}

	ui, _ := wire["uiSchema"].(map[string]any)
	fieldUI, _ := ui["resultsReport"].(map[string]any)
	comps, _ := fieldUI["ui:components"].(map[string]any)
	if comps["stringField"] != "dataReportField" {
		t.Fatalf("stringField = %#v", comps["stringField"])
	}

	bindings, _ := wire["bindings"].(map[string]any)
	chromeDisplay, _ := bindings["chromeDisplay"].(map[string]any)
	display, _ := chromeDisplay["resultsReport"].(map[string]any)
	if display == nil {
		t.Fatalf("bindings.chromeDisplay.resultsReport missing: %#v", bindings["chromeDisplay"])
	}
	if display["title"] != "Risultati finali" {
		t.Fatalf("display title = %#v", display["title"])
	}
	if display["value"] != nil || display["error"] != nil {
		t.Fatalf("value/error = %#v %#v", display["value"], display["error"])
	}
	sections, _ := display["sections"].([]any)
	if len(sections) != 1 {
		t.Fatalf("sections = %#v", sections)
	}
	section, _ := sections[0].(map[string]any)
	if section["id"] != "L1" {
		t.Fatalf("id = %#v", section["id"])
	}
	secs, _ := section["secondaryIds"].([]any)
	if len(secs) != 1 || secs[0] != "L2" {
		t.Fatalf("secondaryIds = %#v", section["secondaryIds"])
	}
	rows, _ := section["rows"].([]any)
	byLabel := map[string]map[string]any{}
	for _, rawRow := range rows {
		row, _ := rawRow.(map[string]any)
		label, _ := row["label"].(string)
		byLabel[label] = row
	}
	assertRow := func(label, value string, tone any) {
		t.Helper()
		row := byLabel[label]
		if row == nil {
			t.Fatalf("missing row %q in %#v", label, byLabel)
		}
		if row["value"] != value {
			t.Fatalf("%s value = %#v, want %q", label, row["value"], value)
		}
		if row["error"] != nil {
			t.Fatalf("%s error = %#v", label, row["error"])
		}
		if row["tone"] != tone {
			t.Fatalf("%s tone = %#v, want %#v", label, row["tone"], tone)
		}
	}
	assertRow("Netto lotto", "500", nil)
	assertRow("Massa netta pannelli", "185", nil)
	assertRow("Plastica", "70", "info")
	assertRow("Alluminio", "30", "info")
	assertRow("mystery", "5", "info")
	assertRow("Totale estratto", "105", nil)
	assertRow("Pannelli vs estratto", "80 kg (56.75675675675676%)", "danger")
}

func TestBuildTaskFormBundleDataReportEmptySections(t *testing.T) {
	cfg := configWithParkedLoadedExtracted(t)
	bundle, err := BuildTaskFormBundle(cfg, EmptyDomain(), ActionableTaskRef{
		JobID: "lot_processing", TaskID: "loadedExtracted", JobInstanceID: "1st",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(bundle.Bindings)
	if err != nil {
		t.Fatal(err)
	}
	var bindings map[string]any
	if err := json.Unmarshal(raw, &bindings); err != nil {
		t.Fatal(err)
	}
	chromeDisplay, _ := bindings["chromeDisplay"].(map[string]any)
	display, _ := chromeDisplay["resultsReport"].(map[string]any)
	if display == nil {
		t.Fatal("missing chromeDisplay.resultsReport")
	}
	sections, ok := display["sections"].([]any)
	if !ok || len(sections) != 0 {
		t.Fatalf("sections = %#v, want []", display["sections"])
	}
	if display["title"] != "Risultati finali" {
		t.Fatalf("title = %#v", display["title"])
	}
}

func TestBuildTaskFormBundleWeightCheckRegisteredData(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	// Probe: truck T1 gross 1000, tare 200 → expected net 800; lots L1+L2 = 800 → Δ 0.
	bundle, err := BuildTaskFormBundle(cfg, dataReportProbeDomain(), ActionableTaskRef{
		JobID: "intake", TaskID: "weightCheck", JobInstanceID: "T1",
	})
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

	chrome, _ := wire["chrome"].([]any)
	var registered map[string]any
	var operator map[string]any
	for _, entry := range chrome {
		rule, _ := entry.(map[string]any)
		switch rule["id"] {
		case "registeredData":
			registered = rule
		case "currentOperator":
			operator = rule
		}
	}
	if registered == nil || registered["kind"] != "dataReport" {
		t.Fatalf("registeredData chrome = %#v", registered)
	}
	if registered["title"] != "Dati registrati" {
		t.Fatalf("title = %#v", registered["title"])
	}
	expr, _ := registered["expr"].(string)
	if expr == "" {
		t.Fatal("registeredData dataReport missing expr")
	}
	if operator == nil || operator["kind"] != "readonly" {
		t.Fatalf("currentOperator must stay readonly: %#v", operator)
	}

	schemaWire, _ := wire["schema"].(map[string]any)
	if _, has := schemaWire["required"]; has {
		t.Fatalf("confirm-only weightCheck schema must omit required (Ajv rejects null); got %#v", schemaWire["required"])
	}

	ui, _ := wire["uiSchema"].(map[string]any)
	fieldUI, _ := ui["registeredData"].(map[string]any)
	comps, _ := fieldUI["ui:components"].(map[string]any)
	if comps["stringField"] != "dataReportField" {
		t.Fatalf("stringField = %#v", comps["stringField"])
	}

	bindings, _ := wire["bindings"].(map[string]any)
	chromeDisplay, _ := bindings["chromeDisplay"].(map[string]any)
	display, _ := chromeDisplay["registeredData"].(map[string]any)
	if display == nil {
		t.Fatalf("bindings.chromeDisplay.registeredData missing: %#v", bindings["chromeDisplay"])
	}
	if display["title"] != "Dati registrati" {
		t.Fatalf("display title = %#v", display["title"])
	}
	if display["value"] != nil || display["error"] != nil {
		t.Fatalf("value/error = %#v %#v", display["value"], display["error"])
	}
	if _, hasSections := display["sections"]; hasSections {
		t.Fatalf("flat weightCheck DTO must not set sections: %#v", display["sections"])
	}
	rows, _ := display["rows"].([]any)
	if len(rows) != 7 {
		t.Fatalf("rows = %#v", rows)
	}
	labels := make([]string, 0, len(rows))
	byLabel := map[string]map[string]any{}
	for _, rawRow := range rows {
		row, _ := rawRow.(map[string]any)
		label, _ := row["label"].(string)
		labels = append(labels, label)
		byLabel[label] = row
	}
	wantOrder := []string{
		"Peso lordo camion", "Lotto L1", "Lotto L2", "Tara camion",
		"Netto atteso (lordo−tara)", "Σ netti lotti", "Δ (Σ − netto atteso)",
	}
	if len(labels) != len(wantOrder) {
		t.Fatalf("row labels = %#v, want %#v", labels, wantOrder)
	}
	for i, want := range wantOrder {
		if labels[i] != want {
			t.Fatalf("row[%d] = %q, want %q (all %#v)", i, labels[i], want, labels)
		}
	}
	assertRow := func(label, value string, tone any) {
		t.Helper()
		row := byLabel[label]
		if row == nil {
			t.Fatalf("missing row %q in %#v", label, byLabel)
		}
		if row["value"] != value {
			t.Fatalf("%s value = %#v, want %q", label, row["value"], value)
		}
		if row["error"] != nil {
			t.Fatalf("%s error = %#v", label, row["error"])
		}
		if row["tone"] != tone {
			t.Fatalf("%s tone = %#v, want %#v", label, row["tone"], tone)
		}
	}
	assertRow("Peso lordo camion", "1000", nil)
	assertRow("Lotto L1", "500", nil)
	assertRow("Lotto L2", "300", nil)
	assertRow("Tara camion", "200", nil)
	assertRow("Netto atteso (lordo−tara)", "800", nil)
	assertRow("Σ netti lotti", "800", nil)
	assertRow("Δ (Σ − netto atteso)", "0 kg", "green")
}

func TestBuildTaskFormBundleDataReportBadExpr(t *testing.T) {
	cfg := configWithParkedLoadedExtracted(t)
	lpVal, _ := cfg.Jobs.Get("lot_processing")
	lp, _ := AsJob(lpVal)
	task, ok := TaskByID(lp.Tasks, "loadedExtracted")
	if !ok {
		t.Fatal("missing parked loadedExtracted")
	}
	payload := taskPayload(task)
	chrome, _ := payload["chrome"].(map[string]any)
	report, _ := chrome["resultsReport"].(map[string]any)
	report["expr"] = "$this is not (( valid"

	bundle, err := BuildTaskFormBundle(cfg, EmptyDomain(), ActionableTaskRef{
		JobID: "lot_processing", TaskID: "loadedExtracted", JobInstanceID: "1st",
	})
	if err == nil {
		t.Fatalf("expected error, got bundle chromeDisplay=%#v", bundle.Bindings["chromeDisplay"])
	}
}

func TestWeighCommitPersistsCustomTareWeightOnPallet(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID, loadID := plantIntakeOneLot(t, c)
	logistic := OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic", "line"}}
	started, err := c.Commit(t.Context(), FeragameScope(), logistic, CommitRequest{
		TaskPath:         "lot_processing/weigh",
		Value:            weighValue((loadID)+".1", 11),
		Mint:             startingNewMint(),
		StreamInstanceID: truckID,
	})
	if err != nil {
		t.Fatal(err)
	}
	value := weighValue(loadID+".1", 30)
	value["tareKind"] = "custom"
	value["customTareWeight"] = 15.0
	result, err := c.Commit(t.Context(), FeragameScope(), logistic, CommitRequest{
		TaskPath:      "lot_processing/weigh",
		JobInstanceID: started.JobInstanceID,
		Value:         value,
	})
	if err != nil {
		t.Fatal(err)
	}
	pallet := result.Domain.Kind("pallet")[loadID+".1"]
	if pallet["tareKind"] != "custom" || pallet["customTareWeight"] != 15.0 {
		t.Fatalf("pallet = %#v, want tareKind custom with customTareWeight 15", pallet)
	}
}

func closeLotSummaryRows(t *testing.T, d Domain, lotID string) (map[string]any, [][2]any) {
	t.Helper()
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := BuildTaskFormBundle(cfg, d, ActionableTaskRef{
		JobID: "lot_processing", TaskID: "closeLot", JobInstanceID: lotID,
	})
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
	display, _ := chromeDisplay["lotSummary"].(map[string]any)
	if display == nil {
		t.Fatalf("bindings.chromeDisplay.lotSummary missing: %#v", bindings["chromeDisplay"])
	}
	if display["error"] != nil {
		t.Fatalf("lotSummary error = %#v", display["error"])
	}
	rawRows, _ := display["rows"].([]any)
	rows := make([][2]any, 0, len(rawRows))
	for _, r := range rawRows {
		row, _ := r.(map[string]any)
		rows = append(rows, [2]any{row["label"], row["value"]})
	}
	return wire, rows
}

// assertCloseLotRows checks fixed head/tail labels in order; middle material rows may shuffle.
func assertCloseLotRows(t *testing.T, rows, want [][2]any, head, tail []string) {
	t.Helper()
	byLabel := map[string]any{}
	for _, row := range rows {
		label, _ := row[0].(string)
		byLabel[label] = row[1]
	}
	if len(rows) != len(want) {
		t.Fatalf("rows = %#v, want %#v", rows, want)
	}
	for _, row := range want {
		label, _ := row[0].(string)
		if !reflect.DeepEqual(byLabel[label], row[1]) {
			t.Fatalf("row %q = %#v, want %#v (rows %#v)", label, byLabel[label], row[1], rows)
		}
	}
	for i, label := range head {
		if got, _ := rows[i][0].(string); got != label {
			t.Fatalf("head[%d] = %q, want %q", i, got, label)
		}
	}
	for i, label := range tail {
		got, _ := rows[len(rows)-len(tail)+i][0].(string)
		if got != label {
			t.Fatalf("tail[%d] = %q, want %q", i, got, label)
		}
	}
}

func TestBuildTaskFormBundleCloseLotSummary(t *testing.T) {
	d := domainFromKinds(map[string]EntityMap{
		"truck": {"T1": {"truckWeight": 1000.0, "lastScaleReading": 200.0}},
		"lot": {
			"L1": {"netWeight": 200.0, "truckId": "T1", "status": "open"},
			// Single pallet and single container exercise the JSONata singleton path.
			"L2": {"netWeight": 0.0, "truckId": "T1", "status": "open"},
		},
		"pallet": {
			"P1": {"lotId": "L1", "weight": 125.0, "progress": "done"},
			"P2": {"lotId": "L1", "weight": 100.0, "progress": "done"},
			"P3": {"lotId": "L2", "progress": "partial"},
		},
		"container": {
			"C1": {"sourceLotId": "L1", "material": "plastica", "weight": 50.0},
			"C2": {"sourceLotId": "L1", "material": "plastica", "weight": 20.0},
			"C3": {"sourceLotId": "L1", "material": "alluminio", "weight": 100.0, "incomplete": true},
			"C4": {"sourceLotId": "L2", "material": "mystery", "weight": 5.0},
		},
	})

	wire, rows := closeLotSummaryRows(t, d, "L1")
	schemaWire, _ := wire["schema"].(map[string]any)
	if _, has := schemaWire["required"]; has {
		t.Fatalf("confirm-only closeLot schema must omit required; got %#v", schemaWire["required"])
	}
	// Material rows follow $distinct over domain map iteration — assert by label, not order.
	assertCloseLotRows(t, rows, [][2]any{
		{"Netto lotto (kg)", "200"},
		{"Bancali pesati", "2 / 2"},
		{"Peso bancali (kg)", "225"},
		{"Bancali completati", "2 / 2"},
		{"Plastica", "70"},
		{"Alluminio (incompleto)", "100"},
		{"Totale recuperato (kg)", "170"},
		{"Resa", "85 %"},
	}, []string{"Netto lotto (kg)", "Bancali pesati", "Peso bancali (kg)", "Bancali completati"}, []string{"Totale recuperato (kg)", "Resa"})

	_, rows = closeLotSummaryRows(t, d, "L2")
	want := [][2]any{
		{"Netto lotto (kg)", "0"},
		{"Bancali pesati", "0 / 1"},
		{"Peso bancali (kg)", "0"},
		{"Bancali completati", "0 / 1"},
		{"mystery", "5"},
		{"Totale recuperato (kg)", "5"},
		{"Resa", nil},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("L2 rows = %#v, want %#v", rows, want)
	}
}

func assertCloseLotSummary(t *testing.T, rows, head, materials, tail [][2]any) {
	t.Helper()
	need := len(head) + len(materials) + len(tail)
	if len(rows) != need {
		t.Fatalf("rows = %#v, want %d entries", rows, need)
	}
	if !reflect.DeepEqual(rows[:len(head)], head) {
		t.Fatalf("head = %#v, want %#v", rows[:len(head)], head)
	}
	gotMid := rows[len(head) : len(rows)-len(tail)]
	if !reflect.DeepEqual(rows[len(rows)-len(tail):], tail) {
		t.Fatalf("tail = %#v, want %#v", rows[len(rows)-len(tail):], tail)
	}
	wantSet := make(map[string]any, len(materials))
	for _, m := range materials {
		wantSet[fmt.Sprint(m[0])] = m[1]
	}
	gotSet := make(map[string]any, len(gotMid))
	for _, m := range gotMid {
		gotSet[fmt.Sprint(m[0])] = m[1]
	}
	if !reflect.DeepEqual(gotSet, wantSet) {
		t.Fatalf("material rows = %#v, want set %#v", gotMid, materials)
	}
}

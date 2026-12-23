package org

import "testing"

func previewStatement(t *testing.T, cfg OrgConfig, domain Domain, subjectID string) passportStatement {
	t.Helper()
	bundle, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{JobID: "issue", TaskID: "lock", JobInstanceID: subjectID}, "")
	if err != nil {
		t.Fatal(err)
	}
	display, _ := bundle.Bindings["chromeDisplay"].(map[string]any)
	preview, _ := display[DPPSnapshotChromeID].(map[string]any)
	statement, ok := preview["passport"].(passportStatement)
	if !ok {
		t.Fatalf("no statement: %#v", preview)
	}
	return statement
}

func TestPassportPreviewStatesWhatThePassportWill(t *testing.T) {
	cfg := syntheticDPPConfig()
	cfg.DPP.Identity.Description = `"Lot " & $lookup($domain.widget, $subjectId).lot`
	cfg.DPP.UNTP = &DPPUNTPConfig{Country: "IT"}
	domain := EmptyDomain()
	putKind(&domain, "widget", EntityMap{"W-7": {"lot": "LOT-7"}})
	domain.JobInstances = []JobInstance{{JobID: "issue", ID: "W-7", Label: "Widget W-7"}}

	got := previewStatement(t, cfg, domain, "W-7")
	record, err := freezeDPP(cfg, newExprDomain(domain, cfg.Catalogs, ""), "W-7", nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := passportStatement{
		ProductName: record.ProductName, Description: record.Description, Lot: record.Lot, Serial: record.Serial, UNTP: record.UNTP,
	}
	if got != want || got.Description != "Lot LOT-7" {
		t.Fatalf("statement %+v, want %+v", got, want)
	}
}

func TestPassportPreviewLeavesOutWhatOnlyTheCommitKnows(t *testing.T) {
	cfg := syntheticDPPConfig()
	lock := cfg.Jobs.Values["issue"].(Job).Tasks[0]
	lock["onSubmit"].(map[string]any)["transform"] = []any{
		map[string]any{"op": "mint", "entity": "widget", "id": "$subjectId", "as": "label", "set": map[string]any{}},
	}
	cfg.DPP.Identity.Description = `"Label " & $label`
	cfg.DPP.Identity.ProductName = `"Costs $label"`
	domain := EmptyDomain()
	putKind(&domain, "widget", EntityMap{"W-7": {}})
	domain.JobInstances = []JobInstance{{JobID: "issue", ID: "W-7", Label: "Widget W-7"}}

	want := passportStatement{ProductName: "Costs $label", Serial: "W-7"}
	if got := previewStatement(t, cfg, domain, "W-7"); got != want {
		t.Fatalf("statement %+v, want %+v", got, want)
	}
}

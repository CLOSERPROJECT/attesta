package org

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestLockLoadRecapExposesLivePassportSnapshot(t *testing.T) {
	cfg := syntheticDPPConfig()
	domain := EmptyDomain()
	putKind(&domain, "widget", EntityMap{
		"W-7": {"lot": "LOT-7", "color": "green"},
	})
	domain.JobInstances = []JobInstance{{JobID: "issue", ID: "W-7", Label: "Widget W-7"}}

	bundle, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "issue", TaskID: "lock", JobInstanceID: "W-7",
	}, "")
	if err != nil {
		t.Fatal(err)
	}

	var found bool
	for _, c := range bundle.Chrome {
		if c.ID != DPPSnapshotChromeID {
			continue
		}
		found = true
		if c.Kind != "dataReport" {
			t.Fatalf("chrome kind = %q", c.Kind)
		}
		if c.Expr != cfg.DPP.Snapshot.Expr {
			t.Fatalf("chrome expr drift from passport.snapshot")
		}
	}
	if !found {
		t.Fatal("missing passportSnapshot chrome")
	}

	ui, _ := bundle.UiSchema[DPPSnapshotChromeID].(map[string]any)
	comps, _ := ui["ui:components"].(map[string]any)
	if comps["stringField"] != "dataReportField" {
		t.Fatalf("ui stringField = %#v", comps["stringField"])
	}

	display, _ := bundle.Bindings["chromeDisplay"].(map[string]any)
	got, _ := display[DPPSnapshotChromeID].(map[string]any)
	if got == nil {
		t.Fatalf("chromeDisplay.%s missing: %#v", DPPSnapshotChromeID, display)
	}

	want := `{"passport":{"productName":"Synth Widget","lot":"LOT-7","serial":"W-7"},"rows":[` +
		`{"error":null,"label":"Subject","tone":null,"value":"W-7"},` +
		`{"error":null,"label":"Color","tone":null,"value":"green"},` +
		`{"error":null,"label":"Lot","tone":null,"value":"LOT-7"}],"title":"Passport"}`
	if gotJSON, _ := json.Marshal(got); string(gotJSON) != want {
		t.Fatalf("preview\ngot  %s\nwant %s", gotJSON, want)
	}
}

func TestLockLoadRecapMatchesCommitFreeze(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	passports := NewMemoryDPPStore()
	cfg := syntheticDPPConfig()
	if err := configs.Put(t.Context(), Scope{Org: "synth", Stream: "synth"}, "v1", cfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), Scope{Org: "synth", Stream: "synth"}, "v1"); err != nil {
		t.Fatal(err)
	}
	domain := EmptyDomain()
	putKind(&domain, "widget", EntityMap{
		"W-3": {"lot": "LOT-3", "color": "red"},
	})
	domain.JobInstances = []JobInstance{{JobID: "issue", ID: "W-3", Label: "Widget W-3"}}
	if err := domains.Put(t.Context(), Scope{Org: "synth", Stream: "synth"}, domain); err != nil {
		t.Fatal(err)
	}

	bundle, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "issue", TaskID: "lock", JobInstanceID: "W-3",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	display, _ := bundle.Bindings["chromeDisplay"].(map[string]any)
	loadSnap, _ := display[DPPSnapshotChromeID].(map[string]any)
	if loadSnap == nil {
		t.Fatal("Load missing passport snapshot chromeDisplay")
	}

	c := &TaskCommitter{
		Domains:    domains,
		Configs:    configs,
		DPPs:       passports,
		Authorizer: AllowAllAuthorizer{},
		Now:        func() time.Time { return time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC) },
	}
	_, err = c.Commit(t.Context(), Scope{Org: "synth", Stream: "synth"}, OperatorIdentity{UserID: "ada", Org: "synth", Roles: []string{"operator"}}, CommitRequest{
		TaskPath:      "issue/lock",
		JobInstanceID: "W-3",
		Value:         map[string]any{"ack": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	rec, err := passports.Get(t.Context(), Scope{Org: "synth", Stream: "synth"}, "W-3")
	if err != nil {
		t.Fatal(err)
	}

	assertPreviewIsFrozen(t, loadSnap, rec)
}

func assertPreviewIsFrozen(t *testing.T, preview map[string]any, rec DPPRecord) {
	t.Helper()
	var shown []PassportFact
	for _, raw := range preview["rows"].([]any) {
		row := raw.(map[string]any)
		if row["error"] == nil {
			shown = append(shown, PassportFact{Label: row["label"].(string), Value: row["value"]})
		}
	}
	var frozen []PassportFact
	for _, fact := range rec.Facts {
		frozen = append(frozen, PassportFact{Label: joinGroup(fact.Group, fact.Label), Value: fact.Value})
	}
	if !reflect.DeepEqual(shown, frozen) {
		t.Fatalf("preview and freeze differ\nshown  %#v\nfrozen %#v", shown, frozen)
	}
	if title, _ := preview["title"].(string); title != rec.Title {
		t.Fatalf("title: shown %q, frozen %q", title, rec.Title)
	}
}

func TestPassportPreviewWithoutRowsShowsTheFrozenFacts(t *testing.T) {
	cfg := syntheticDPPConfig()
	cfg.DPP.Snapshot.Expr = `{
		"weight": 12.5,
		"checked": false,
		"note": "ask ada@example.org",
		"qa": {"by": "bob@example.org", "result": "ok"},
		"lot": $lookup($domain.widget, $subjectId).lot
	}`
	domain := EmptyDomain()
	putKind(&domain, "widget", EntityMap{"W-7": {"lot": "LOT-7"}})
	domain.JobInstances = []JobInstance{{JobID: "issue", ID: "W-7", Label: "Widget W-7"}}

	bundle, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "issue", TaskID: "lock", JobInstanceID: "W-7",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	display, _ := bundle.Bindings["chromeDisplay"].(map[string]any)
	preview, _ := display[DPPSnapshotChromeID].(map[string]any)
	if preview == nil {
		t.Fatalf("no preview: %#v", display)
	}
	record, err := freezeDPP(cfg, newExprDomain(domain, cfg.Catalogs, ""), "W-7", nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	assertPreviewIsFrozen(t, preview, record)

	got, _ := json.Marshal(preview)
	want := `{"emailLeftOut":["Note","Qa · By"],"passport":{"productName":"Synth Widget","lot":"LOT-7","serial":"W-7"},"rows":[` +
		`{"error":null,"label":"Checked","tone":null,"value":false},` +
		`{"error":null,"label":"Lot","tone":null,"value":"LOT-7"},` +
		`{"error":null,"label":"Qa · Result","tone":null,"value":"ok"},` +
		`{"error":null,"label":"Weight","tone":null,"value":12.5}]}`
	if string(got) != want {
		t.Fatalf("preview\ngot  %s\nwant %s", got, want)
	}
}

func rowsConfig() OrgConfig {
	return OrgConfig{DPP: &DPPConfig{Snapshot: DPPSnapshotConfig{Expr: `{"rows": $rows}`}}}
}

func TestPassportPreviewShowsNoOtherKeyWhenThereAreNoRows(t *testing.T) {
	got, _ := json.Marshal(passportPreview(rowsConfig(), map[string]any{"title": "Passport", "spare": "not published"}))
	if want := `{"rows":[],"title":"Passport"}`; string(got) != want {
		t.Fatalf("preview\ngot  %s\nwant %s", got, want)
	}
}

func TestPassportPreviewKeepsTonesAndErrorsOfRows(t *testing.T) {
	got := passportPreview(rowsConfig(), map[string]any{
		"title": "Passport",
		"spare": "not published",
		"rows": []any{
			map[string]any{"label": "Weight", "value": 3.0, "tone": "warning"},
			map[string]any{"label": "Balance", "value": nil, "error": "Does not add up", "tone": "danger"},
			map[string]any{"label": "Empty", "value": ""},
			map[string]any{"label": "Contact", "value": "ada@example.org"},
			map[string]any{"label": "bob@example.org", "value": "x"},
		},
	})
	encoded, _ := json.Marshal(got)
	want := `{"emailLeftOut":["Contact",""],"errorsLeftOut":true,"rows":[` +
		`{"error":null,"label":"Weight","tone":"warning","value":3},` +
		`{"error":"Does not add up","label":"Balance","tone":"danger","value":null}],"title":"Passport"}`
	if string(encoded) != want {
		t.Fatalf("preview\ngot  %s\nwant %s", encoded, want)
	}
}

func TestLockLoadSkipsPassportChromeWithoutOptIn(t *testing.T) {
	cfg := syntheticDPPConfig()
	lock := cfg.Jobs.Values["issue"].(Job).Tasks[0]
	onSubmit := lock["onSubmit"].(map[string]any)
	delete(onSubmit, "passport")

	domain := EmptyDomain()
	putKind(&domain, "widget", EntityMap{"W-1": {"lot": "L"}})
	bundle, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "issue", TaskID: "lock", JobInstanceID: "W-1",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range bundle.Chrome {
		if c.ID == DPPSnapshotChromeID {
			t.Fatal("passportSnapshot chrome without onSubmit.passport")
		}
	}
	display, _ := bundle.Bindings["chromeDisplay"].(map[string]any)
	if _, has := display[DPPSnapshotChromeID]; has {
		t.Fatal("chromeDisplay passportSnapshot without opt-in")
	}
}

// Provisional / upcoming schema preview uses empty/"new" JobInstanceID.
// Injecting passportSnapshot without a subject left chromeDisplay empty and the
// SPA painted chrome-display-missing on Feragame lock (Verifica dati e DPP).
func TestProvisionalLockOmitsPassportChromeWithoutSubject(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := BuildTaskFormBundle(cfg, EmptyDomain(), ActionableTaskRef{
		JobID: "lot_processing", TaskID: "lock", JobInstanceID: "",
	}, "")
	if err != nil {
		t.Fatalf("provisional lock hydrate: %v", err)
	}
	for _, c := range bundle.Chrome {
		if c.ID == DPPSnapshotChromeID {
			t.Fatal("provisional lock must not inject passportSnapshot without subject")
		}
	}
	display, _ := bundle.Bindings["chromeDisplay"].(map[string]any)
	if _, has := display[DPPSnapshotChromeID]; has {
		t.Fatalf("chromeDisplay must omit passportSnapshot: %#v", display)
	}
	props, _ := bundle.Schema["properties"].(map[string]any)
	if props["ack"] != nil {
		t.Fatalf("ack schema must be absent: %#v", bundle.Schema)
	}
	if props[DPPSnapshotChromeID] != nil {
		t.Fatalf("passportSnapshot must not merge into provisional schema: %#v", props)
	}
}

func TestPrepStripsInjectedPassportSnapshotChrome(t *testing.T) {
	task := map[string]any{
		"onSubmit": map[string]any{"passport": true},
		"schema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"ack": map[string]any{"type": "boolean"},
			},
		},
	}
	got, err := prepTaskSubmission(task, map[string]any{
		"ack":               true,
		DPPSnapshotChromeID: "ignored",
	}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, has := got.Facts[DPPSnapshotChromeID]; has {
		t.Fatalf("facts still have chrome: %#v", got.Facts)
	}
	if got.Facts["ack"] != true {
		t.Fatalf("facts = %#v", got.Facts)
	}
}

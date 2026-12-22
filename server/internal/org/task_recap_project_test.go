package org

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func TestProjectTaskRecapReservedIDColumn(t *testing.T) {
	cfg := OrgConfig{
		Jobs: OrderedObject{
			Keys: []string{"j"},
			Values: map[string]any{
				"j": Job{Tasks: []TaskConfig{{
					"id": "t",
					"recap": map[string]any{
						"entity": "lot",
						"columns": []any{
							map[string]any{"field": "id"},
							map[string]any{"field": "numeroFir", "title": "FIR"},
						},
					},
				}}},
			},
		},
	}
	domain := domainFromKinds(map[string]EntityMap{
		"lot": {
			"L1": {"numeroFir": "FIR-1"},
		},
	})
	domain.Submissions = []Submission{{
		JobID: "j", TaskID: "t", JobInstanceID: "i1",
		Timestamp: "2026-01-01T10:00:00Z", UserID: "ada",
		EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "lot", ID: "L1"}},
	}}

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i1"}, TaskRecapPage{})
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Rows) != 1 {
		t.Fatalf("rows = %#v", table.Rows)
	}
	row := table.Rows[0]
	if row.Key != "L1" || row.Cells["id"] != "L1" || row.Cells["numeroFir"] != "FIR-1" {
		t.Fatalf("row = %#v", row)
	}
	if columnByKey(table.Columns, "id").Title != "Id" {
		t.Fatalf("id column title = %#v", table.Columns)
	}
}

func TestProjectTaskRecapMintAndPatchSameEntityKeepsMinted(t *testing.T) {
	cfg := OrgConfig{
		RoleDefs: []RoleDef{{Slug: "line", Name: "Line operator"}},
		Jobs: OrderedObject{
			Keys: []string{"j"},
			Values: map[string]any{
				"j": Job{Tasks: []TaskConfig{{
					"id": "t",
					"recap": map[string]any{
						"entity": "lot",
						"columns": []any{
							map[string]any{"field": "client", "title": "Cliente"},
							map[string]any{"field": "netWeight"},
						},
					},
				}}},
			},
		},
	}
	domain := domainFromKinds(map[string]EntityMap{
		"lot": {
			"L1": {"client": "CO", "netWeight": 50.0, "notes": "later"},
		},
	})
	domain.Submissions = []Submission{
		{
			JobID: "j", TaskID: "t", JobInstanceID: "i1",
			Timestamp: "2026-01-01T10:00:00Z", UserID: "ada", UserName: "Ada", Role: "logistic",
			EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "lot", ID: "L1"}},
			Facts:           map[string]any{"client": "CO"},
		},
		{
			JobID: "j", TaskID: "t", JobInstanceID: "i1",
			Timestamp: "2026-01-01T11:00:00Z", UserID: "bob", UserName: "Bob", Role: "line",
			EntitiesTouched: []EntityTouch{{Op: "patch", Entity: "lot", ID: "L1"}},
			Facts:           map[string]any{"netWeight": 50.0},
		},
	}

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i1"}, TaskRecapPage{})
	if err != nil {
		t.Fatal(err)
	}
	if table.Mode != taskRecapModeEntity || len(table.Rows) != 1 {
		t.Fatalf("table = %#v", table)
	}
	row := table.Rows[0]
	if row.Key != "L1" {
		t.Fatalf("row = %#v", row)
	}
	if row.UserID != "bob" || row.UserName != "Bob" || row.SubmissionID != "2026-01-01T11:00:00Z" {
		t.Fatalf("latest actor = %#v", row)
	}
	if row.Role != "line" || row.RoleName != "Line operator" {
		t.Fatalf("latest actor's role = %q %q", row.Role, row.RoleName)
	}
	if row.Cells["client"] != "CO" || row.Cells["netWeight"] != 50.0 {
		t.Fatalf("current cells = %#v", row.Cells)
	}
	if columnByKey(table.Columns, "client").Title != "Cliente" ||
		columnByKey(table.Columns, "netWeight").Title != "netWeight" {
		t.Fatalf("columns = %#v", table.Columns)
	}
}

func TestProjectTaskRecapMintManyTwoEntities(t *testing.T) {
	cfg := OrgConfig{
		Jobs: OrderedObject{
			Keys: []string{"j"},
			Values: map[string]any{
				"j": Job{Tasks: []TaskConfig{{
					"id": "t",
					"recap": map[string]any{
						"entity":  "pallet",
						"columns": []any{map[string]any{"field": "lotId"}, map[string]any{"field": "weight"}},
					},
				}}},
			},
		},
	}
	domain := domainFromKinds(map[string]EntityMap{
		"pallet": {
			"P.1": {"lotId": "L1", "weight": 10.0},
			"P.2": {"lotId": "L1", "weight": 20.0},
		},
	})
	domain.Submissions = []Submission{{
		JobID: "j", TaskID: "t", JobInstanceID: "L1",
		Timestamp: "2026-01-01T10:00:00Z", UserID: "ada",
		EntitiesTouched: []EntityTouch{
			{Op: "mint", Entity: "pallet", ID: "P.1"},
			{Op: "mint", Entity: "pallet", ID: "P.2"},
		},
	}}

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "L1"}, TaskRecapPage{})
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Rows) != 2 {
		t.Fatalf("rows = %#v", table.Rows)
	}
	if table.Rows[0].Key != "P.1" || table.Rows[1].Key != "P.2" {
		t.Fatalf("keys = %q %q", table.Rows[0].Key, table.Rows[1].Key)
	}
	if table.Rows[1].Cells["weight"] != 20.0 {
		t.Fatalf("rows = %#v", table.Rows)
	}
}

func TestProjectTaskRecapPatchesKeepLatestActorAcrossSubmissions(t *testing.T) {
	cfg := OrgConfig{
		Jobs: OrderedObject{
			Keys: []string{"j"},
			Values: map[string]any{
				"j": Job{Tasks: []TaskConfig{{
					"id": "weigh",
					"recap": map[string]any{
						"entity":  "pallet",
						"columns": []any{map[string]any{"field": "weight"}},
					},
				}}},
			},
		},
	}
	domain := domainFromKinds(map[string]EntityMap{
		"pallet": {
			"P.1": {"weight": 99.0},
			"P.2": {"weight": 11.0},
		},
	})
	domain.Submissions = []Submission{
		{
			JobID: "j", TaskID: "weigh", JobInstanceID: "L1",
			Timestamp: "2026-01-01T10:00:00Z", UserID: "ada", UserName: "Ada",
			EntitiesTouched: []EntityTouch{{Op: "patch", Entity: "pallet", ID: "P.1"}},
		},
		{
			JobID: "j", TaskID: "weigh", JobInstanceID: "L1",
			Timestamp: "2026-01-01T10:00:01Z", UserID: "bob", UserName: "Bob",
			EntitiesTouched: []EntityTouch{{Op: "patch", Entity: "pallet", ID: "P.2"}},
		},
		{
			JobID: "j", TaskID: "weigh", JobInstanceID: "L1",
			Timestamp: "2026-01-01T10:00:02Z", UserID: "cara", UserName: "Cara",
			EntitiesTouched: []EntityTouch{{Op: "patch", Entity: "pallet", ID: "P.1"}},
		},
	}

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "weigh", JobInstanceID: "L1"}, TaskRecapPage{})
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Rows) != 2 {
		t.Fatalf("rows = %#v", table.Rows)
	}
	// Newest latest-touch first: P.1 @ :02, then P.2 @ :01.
	if table.Rows[0].Key != "P.1" || table.Rows[0].UserName != "Cara" {
		t.Fatalf("first = %#v", table.Rows[0])
	}
	if table.Rows[1].Key != "P.2" || table.Rows[1].UserName != "Bob" {
		t.Fatalf("second = %#v", table.Rows[1])
	}
	if table.Rows[0].Cells["weight"] != 99.0 {
		t.Fatalf("current weight = %#v", table.Rows[0].Cells)
	}
}

func TestProjectTaskRecapJobInstanceScoping(t *testing.T) {
	cfg := OrgConfig{
		Jobs: OrderedObject{
			Keys: []string{"j"},
			Values: map[string]any{
				"j": Job{Tasks: []TaskConfig{{
					"id": "t",
					"recap": map[string]any{
						"entity":  "lot",
						"columns": []any{map[string]any{"field": "client"}},
					},
				}}},
			},
		},
	}
	domain := domainFromKinds(map[string]EntityMap{
		"lot": {
			"A": {"client": "CO"},
			"B": {"client": "DA"},
		},
	})
	domain.Submissions = []Submission{
		{
			JobID: "j", TaskID: "t", JobInstanceID: "truck-a",
			Timestamp: "t1", UserID: "ada",
			EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "lot", ID: "A"}},
		},
		{
			JobID: "j", TaskID: "t", JobInstanceID: "truck-b",
			Timestamp: "t2", UserID: "bob",
			EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "lot", ID: "B"}},
		},
	}

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "truck-a"}, TaskRecapPage{})
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Rows) != 1 || table.Rows[0].Key != "A" {
		t.Fatalf("scoped = %#v", table.Rows)
	}
}

func TestProjectTaskRecapSkipsMissingDomainEntity(t *testing.T) {
	cfg := OrgConfig{
		Jobs: OrderedObject{
			Keys: []string{"j"},
			Values: map[string]any{
				"j": Job{Tasks: []TaskConfig{{
					"id": "t",
					"recap": map[string]any{
						"entity":  "lot",
						"columns": []any{map[string]any{"field": "client"}},
					},
				}}},
			},
		},
	}
	domain := domainFromKinds(map[string]EntityMap{
		"lot": {"keep": {"client": "CO"}},
	})
	domain.Submissions = []Submission{{
		JobID: "j", TaskID: "t", JobInstanceID: "i",
		Timestamp: "t1", UserID: "ada",
		EntitiesTouched: []EntityTouch{
			{Op: "mint", Entity: "lot", ID: "gone"},
			{Op: "mint", Entity: "lot", ID: "keep"},
		},
	}}

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i"}, TaskRecapPage{})
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Rows) != 1 || table.Rows[0].Key != "keep" {
		t.Fatalf("rows = %#v", table.Rows)
	}
}

func TestProjectTaskRecapLabelsFromMapsStringKeys(t *testing.T) {
	cfg := OrgConfig{
		Catalogs: map[string]any{
			"clients": []any{
				map[string]any{"key": "CO", "label": "Comieco"},
				map[string]any{"key": "DA", "label": "Danone"},
			},
		},
		Jobs: OrderedObject{
			Keys: []string{"j"},
			Values: map[string]any{
				"j": Job{Tasks: []TaskConfig{{
					"id": "t",
					"recap": map[string]any{
						"entity": "lot",
						"columns": []any{
							map[string]any{"field": "client", "labelsFrom": "clients"},
							map[string]any{"field": "closed", "labelsFrom": "clients"},
							map[string]any{"field": "netWeight"},
						},
					},
				}}},
			},
		},
	}
	domain := domainFromKinds(map[string]EntityMap{
		"lot": {
			"L1": {
				"client":    "CO",
				"closed":    true,
				"netWeight": 12.5,
			},
			"L2": {
				"client": "UNKNOWN",
			},
			"L3": {
				"closed": false,
			},
		},
	})
	domain.Submissions = []Submission{
		{
			JobID: "j", TaskID: "t", JobInstanceID: "i1",
			Timestamp: "2026-01-01T10:00:00Z", UserID: "ada",
			EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "lot", ID: "L1"}},
		},
		{
			JobID: "j", TaskID: "t", JobInstanceID: "i1",
			Timestamp: "2026-01-01T10:00:01Z", UserID: "bob",
			EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "lot", ID: "L2"}},
		},
		{
			JobID: "j", TaskID: "t", JobInstanceID: "i1",
			Timestamp: "2026-01-01T10:00:02Z", UserID: "cara",
			EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "lot", ID: "L3"}},
		},
	}

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i1"}, TaskRecapPage{})
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Rows) != 3 {
		t.Fatalf("rows = %#v", table.Rows)
	}
	l3, l2, l1 := table.Rows[0], table.Rows[1], table.Rows[2]
	if l1.Cells["client"] != "Comieco" {
		t.Fatalf("mapped label = %#v", l1.Cells["client"])
	}
	if l1.Cells["closed"] != true {
		t.Fatalf("bool unchanged = %#v", l1.Cells["closed"])
	}
	if l1.Cells["netWeight"] != 12.5 {
		t.Fatalf("unmapped scalar = %#v", l1.Cells["netWeight"])
	}
	if l2.Cells["client"] != "UNKNOWN" {
		t.Fatalf("missing catalog key keeps raw = %#v", l2.Cells["client"])
	}
	if _, has := l3.Cells["client"]; has {
		t.Fatalf("omitted fact must stay absent, cells = %#v", l3.Cells)
	}
	if l3.Cells["closed"] != false {
		t.Fatalf("unmapped bool = %#v", l3.Cells["closed"])
	}
}

func TestProjectTaskRecapSubmissionModeUnionKeys(t *testing.T) {
	cfg := OrgConfig{
		Jobs: OrderedObject{
			Keys: []string{"j"},
			Values: map[string]any{
				"j": Job{Tasks: []TaskConfig{{
					"id": "t",
					"schema": map[string]any{
						"properties": map[string]any{
							"a": map[string]any{"title": "Alpha"},
							"b": map[string]any{"title": "Bravo"},
						},
					},
				}}},
			},
		},
	}
	domain := EmptyDomain()
	domain.Submissions = []Submission{
		{
			JobID: "j", TaskID: "t", JobInstanceID: "i",
			Timestamp: "t1", UserID: "ada",
			Facts: map[string]any{"b": 1},
		},
		{
			JobID: "j", TaskID: "t", JobInstanceID: "i",
			Timestamp: "t2", UserID: "bob", UserName: "Bob",
			Facts: map[string]any{"a": 2, "c": 3},
		},
	}

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i"}, TaskRecapPage{})
	if err != nil {
		t.Fatal(err)
	}
	if table.Mode != taskRecapModeSubmission {
		t.Fatalf("mode = %q", table.Mode)
	}
	if len(table.Columns) != 3 || table.Columns[0].Key != "b" || table.Columns[0].Title != "Bravo" {
		t.Fatalf("columns = %#v", table.Columns)
	}
	if table.Columns[1].Key != "a" || table.Columns[1].Title != "Alpha" || table.Columns[2].Key != "c" || table.Columns[2].Title != "c" {
		t.Fatalf("union = %#v", table.Columns)
	}
	if len(table.Rows) != 2 || table.Rows[0].UserName != "Bob" {
		t.Fatalf("rows = %#v", table.Rows)
	}
	if table.Rows[1].Key != "t1" || table.Rows[1].Cells["b"] != 1 {
		t.Fatalf("oldest last = %#v", table.Rows[1])
	}
}

func TestPageRows(t *testing.T) {
	rows := make([]TaskRecapRow, 25)
	for i := range rows {
		rows[i] = TaskRecapRow{Key: string(rune('a' + i))}
	}
	cases := []struct {
		name       string
		offset     int
		wantOffset int
		wantLen    int
		wantFirst  string
	}{
		{"first", 0, 0, 7, "a"},
		{"middle", 7, 7, 7, "h"},
		{"partial last", 21, 21, 4, "v"},
		{"past end clamps to last page", 40, 21, 4, "v"},
		{"negative offset", -3, 0, 7, "a"},
		{"off-page offset floors to its page", 3, 0, 7, "a"},
		{"inside second page", 10, 7, 7, "h"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, offset := pageRows(rows, tc.offset, 7)
			if offset != tc.wantOffset || len(got) != tc.wantLen || got[0].Key != tc.wantFirst {
				t.Fatalf("got offset %d rows %d first %q", offset, len(got), got[0].Key)
			}
		})
	}

	empty, offset := pageRows([]TaskRecapRow{}, 7, 7)
	if offset != 0 || empty == nil || len(empty) != 0 {
		t.Fatalf("empty = %#v offset %d", empty, offset)
	}
}

func TestProjectTaskRecapFormatAndScope(t *testing.T) {
	cfg := OrgConfig{
		Catalogs: map[string]any{
			"materials": []any{
				map[string]any{"key": "glass", "label": "Glass", "color": "cyan"},
				map[string]any{"key": "plastic", "label": "Plastic", "color": "orange"},
				map[string]any{"key": "alu", "label": "Aluminium", "color": "teal"},
				map[string]any{"key": "paper", "label": "Paper"},
			},
		},
		Jobs: OrderedObject{
			Keys: []string{"j"},
			Values: map[string]any{
				"j": Job{Tasks: []TaskConfig{{
					"id":     "t",
					"submit": "many",
					"scope":  map[string]any{"field": "material", "from": "materials"},
					"recap": map[string]any{
						"entity": "container",
						"columns": []any{
							map[string]any{"field": "id", "title": "Id"},
							map[string]any{"field": "incomplete", "title": "Incomplete", "format": "check"},
						},
					},
				}}},
			},
		},
	}
	domain := domainFromKinds(map[string]EntityMap{
		"container": {
			"C-plastic-late":  {"material": "plastic", "incomplete": false},
			"C-alu":           {"material": "alu", "incomplete": true},
			"C-glass":         {"material": "glass", "incomplete": false},
			"C-plastic-early": {"material": "plastic", "incomplete": true},
			"C-unknown":       {"material": "zzUnknown", "incomplete": false},
			"C-empty":         {"incomplete": false},
		},
	})
	// Touch order deliberately interleaved so catalog reordering is visible.
	domain.Submissions = []Submission{
		{
			JobID: "j", TaskID: "t", JobInstanceID: "i1",
			Timestamp: "2026-01-01T10:00:05Z", UserID: "ada",
			EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "container", ID: "C-plastic-late"}},
		},
		{
			JobID: "j", TaskID: "t", JobInstanceID: "i1",
			Timestamp: "2026-01-01T10:00:01Z", UserID: "ada",
			EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "container", ID: "C-alu"}},
		},
		{
			JobID: "j", TaskID: "t", JobInstanceID: "i1",
			Timestamp: "2026-01-01T10:00:02Z", UserID: "ada",
			EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "container", ID: "C-glass"}},
		},
		{
			JobID: "j", TaskID: "t", JobInstanceID: "i1",
			Timestamp: "2026-01-01T10:00:03Z", UserID: "ada",
			EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "container", ID: "C-plastic-early"}},
		},
		{
			JobID: "j", TaskID: "t", JobInstanceID: "i1",
			Timestamp: "2026-01-01T10:00:04Z", UserID: "ada",
			EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "container", ID: "C-unknown"}},
		},
		{
			JobID: "j", TaskID: "t", JobInstanceID: "i1",
			Timestamp: "2026-01-01T10:00:06Z", UserID: "ada",
			EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "container", ID: "C-empty"}},
		},
	}

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i1"}, TaskRecapPage{})
	if err != nil {
		t.Fatal(err)
	}
	wantOptions := []TaskRecapScopeOption{
		{ScopeOption{Key: "glass", Label: "Glass", Palette: "cyan"}, 1},
		{ScopeOption{Key: "plastic", Label: "Plastic", Palette: "orange"}, 2},
		{ScopeOption{Key: "alu", Label: "Aluminium", Palette: "teal"}, 1},
		{ScopeOption{Key: "paper", Label: "Paper"}, 0},
	}
	if table.Scope == nil || table.Scope.Field != "material" || len(table.Scope.Options) != len(wantOptions) {
		t.Fatalf("scope = %#v", table.Scope)
	}
	for i, want := range wantOptions {
		if table.Scope.Options[i] != want {
			t.Fatalf("options[%d] = %#v, want %#v", i, table.Scope.Options[i], want)
		}
	}
	wire, err := json.Marshal(table.Scope.Options)
	if err != nil {
		t.Fatal(err)
	}
	wantWire := `[{"key":"glass","label":"Glass","palette":"cyan","count":1},` +
		`{"key":"plastic","label":"Plastic","palette":"orange","count":2},` +
		`{"key":"alu","label":"Aluminium","palette":"teal","count":1},` +
		`{"key":"paper","label":"Paper","count":0}]`
	if string(wire) != wantWire {
		t.Fatalf("options wire = %s, want %s", wire, wantWire)
	}
	incompleteCol := columnByKey(table.Columns, "incomplete")
	if incompleteCol == nil || incompleteCol.Format != taskRecapFormatCheck {
		t.Fatalf("incomplete format = %#v", incompleteCol)
	}

	addr := SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i1"}
	project := func(page TaskRecapPage) TaskRecapTable {
		t.Helper()
		got, err := ProjectTaskRecap(cfg, domain, addr, page)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	// Filter runs before paging; counts stay whole-set.
	def := project(TaskRecapPage{})
	if def.Limit != TaskRecapPageSize || def.Scope.Active != "glass" || def.Total != 1 || len(def.Rows) != 1 || def.Rows[0].Key != "C-glass" {
		t.Fatalf("default filter = limit=%d active=%q total=%d rows=%#v", def.Limit, def.Scope.Active, def.Total, rowKeys(def.Rows))
	}
	if def.Rows[0].Cells["incomplete"] != false {
		t.Fatalf("false still present for SPA = %#v", def.Rows[0].Cells["incomplete"])
	}
	if got := project(TaskRecapPage{Scope: "nope"}).Scope.Active; got != "glass" {
		t.Fatalf("unknown key clamps to first, got %q", got)
	}
	plastic := project(TaskRecapPage{Scope: "plastic"})
	if plastic.Scope.Active != "plastic" || plastic.Total != 2 || len(plastic.Rows) != 2 {
		t.Fatalf("plastic = active=%q total=%d rows=%#v", plastic.Scope.Active, plastic.Total, rowKeys(plastic.Rows))
	}
	if plastic.Rows[0].Key != "C-plastic-late" || plastic.Rows[1].Key != "C-plastic-early" {
		t.Fatalf("plastic newest first = %#v", rowKeys(plastic.Rows))
	}
	for i, want := range wantOptions {
		if plastic.Scope.Options[i] != want {
			t.Fatalf("plastic options[%d] = %#v, want %#v", i, plastic.Scope.Options[i], want)
		}
	}
	if paper := project(TaskRecapPage{Scope: "paper"}); paper.Scope.Active != "paper" || paper.Total != 0 || len(paper.Rows) != 0 {
		t.Fatalf("paper = active=%q total=%d rows=%#v", paper.Scope.Active, paper.Total, rowKeys(paper.Rows))
	}
	if far := project(TaskRecapPage{Scope: "plastic", Offset: 99}); far.Offset != 0 || far.Total != 2 || len(far.Rows) != 2 {
		t.Fatalf("offset past end = offset=%d rows=%#v", far.Offset, rowKeys(far.Rows))
	}
}

func TestProjectTaskRecapPagesAtServerSize(t *testing.T) {
	cfg := OrgConfig{Jobs: OrderedObject{Keys: []string{"j"}, Values: map[string]any{
		"j": Job{Tasks: []TaskConfig{{"id": "t", "submit": "many"}}},
	}}}
	var domain Domain
	for i := range 10 {
		domain.Submissions = append(domain.Submissions, Submission{
			JobID: "j", TaskID: "t", JobInstanceID: "i",
			Timestamp: fmt.Sprintf("2026-01-01T10:00:%02dZ", i), Facts: map[string]any{"n": i},
		})
	}
	addr := SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i"}
	first, err := ProjectTaskRecap(cfg, domain, addr, TaskRecapPage{})
	if err != nil {
		t.Fatal(err)
	}
	if first.Limit != TaskRecapPageSize || first.Total != 10 || first.Offset != 0 || len(first.Rows) != TaskRecapPageSize {
		t.Fatalf("first = limit=%d total=%d offset=%d rows=%d", first.Limit, first.Total, first.Offset, len(first.Rows))
	}
	last, err := ProjectTaskRecap(cfg, domain, addr, TaskRecapPage{Offset: 999})
	if err != nil {
		t.Fatal(err)
	}
	if last.Offset != TaskRecapPageSize || len(last.Rows) != 3 {
		t.Fatalf("last = offset=%d rows=%d", last.Offset, len(last.Rows))
	}
}

func TestProjectTaskRecapSubmissionModeNarrowsByScope(t *testing.T) {
	cfg := OrgConfig{
		Catalogs: map[string]any{"materials": []any{
			map[string]any{"key": "glass", "label": "Glass"},
			map[string]any{"key": "paper", "label": "Paper"},
		}},
		Jobs: OrderedObject{Keys: []string{"j"}, Values: map[string]any{
			"j": Job{Tasks: []TaskConfig{{
				"id": "t", "submit": "many",
				"scope": map[string]any{"field": "material", "from": "materials"},
			}}},
		}},
	}
	domain := Domain{Submissions: []Submission{
		{JobID: "j", TaskID: "t", JobInstanceID: "i", Timestamp: "2026-01-01T10:00:01Z", Facts: map[string]any{"material": "glass"}},
		{JobID: "j", TaskID: "t", JobInstanceID: "i", Timestamp: "2026-01-01T10:00:02Z", Facts: map[string]any{"material": "paper"}},
		{JobID: "j", TaskID: "t", JobInstanceID: "i", Timestamp: "2026-01-01T10:00:03Z", Facts: map[string]any{"material": "paper"}},
	}}
	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i"}, TaskRecapPage{Scope: "paper"})
	if err != nil {
		t.Fatal(err)
	}
	if table.Mode != taskRecapModeSubmission || table.Scope.Active != "paper" || table.Total != 2 {
		t.Fatalf("table = mode=%q active=%q total=%d", table.Mode, table.Scope.Active, table.Total)
	}
	if table.Scope.Options[0].Count != 1 || table.Scope.Options[1].Count != 2 {
		t.Fatalf("counts = %#v", table.Scope.Options)
	}
	if got := rowKeys(table.Rows); got[0] != "2026-01-01T10:00:03Z" || got[1] != "2026-01-01T10:00:02Z" {
		t.Fatalf("rows = %#v", got)
	}
}

func rowKeys(rows []TaskRecapRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Key
	}
	return out
}

func TestSubmissionRecapTitlesNestedProperties(t *testing.T) {
	cfg := fileFieldsConfig(t)
	job, _ := AsJob(cfg.Jobs.Values["job"])
	task, _ := TaskByID(job.Tasks, "inspect")
	props := nodeAt(t, task, "schema/properties")
	nodeAt(t, props, "panels/items/properties")["site"] = map[string]any{
		"type": "object", "title": "Sito", "properties": map[string]any{"rows": map[string]any{
			"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{"kg": map[string]any{"type": "number", "title": "Peso"}}},
		}},
	}
	domain := Domain{Submissions: []Submission{{JobID: "job", TaskID: "inspect", JobInstanceID: "J", Timestamp: "t", Facts: map[string]any{
		"note": "x", "undeclared": map[string]any{"a": 1}, "site": map[string]any{}, "reports": []any{}, "panels": []any{},
	}}}}
	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "job", TaskID: "inspect", JobInstanceID: "J"}, TaskRecapPage{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]map[string]string{}
	for _, col := range table.Columns {
		got[col.Key] = col.Titles
	}
	want := map[string]map[string]string{
		"note": nil, "undeclared": nil, "reports": nil,
		"site":   {"plan": "Plan"},
		"panels": {"thermography": "Thermography", "reports": "Panel reports", "site": "Sito", "site.rows.kg": "Peso"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("titles = %v, want %v", got, want)
	}
	if raw, _ := json.Marshal(TaskRecapCol{Key: "note", Title: "Note"}); string(raw) != `{"key":"note","title":"Note"}` {
		t.Errorf("a column without nested titles = %s", raw)
	}
}

func TestSubmissionsShowTheRoleActedIn(t *testing.T) {
	cfg := OrgConfig{
		RoleDefs: []RoleDef{{Slug: "line", Name: "Line operator"}},
		Jobs: OrderedObject{Keys: []string{"j"}, Values: map[string]any{
			"j": Job{Tasks: []TaskConfig{{"id": "t"}}},
		}},
	}
	domain := EmptyDomain()
	domain.Submissions = []Submission{
		{JobID: "j", TaskID: "t", JobInstanceID: "i1", Timestamp: "2026-01-01T10:00:00Z", UserID: "ada", Role: "retired"},
		{JobID: "j", TaskID: "t", JobInstanceID: "i1", Timestamp: "2026-01-01T11:00:00Z", UserID: "bob", Role: "line"},
	}

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i1"}, TaskRecapPage{})
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Rows) != 2 || table.Rows[0].Role != "line" || table.Rows[0].RoleName != "Line operator" ||
		table.Rows[1].Role != "retired" || table.Rows[1].RoleName != "retired" {
		t.Errorf("recap rows = %+v", table.Rows)
	}

	subs := OrgTimelineSubmissions(cfg, domain, "j", "i1", "t")
	if len(subs) != 2 || subs[0].Role != "retired" || subs[0].RoleName != "retired" ||
		subs[1].Role != "line" || subs[1].RoleName != "Line operator" {
		t.Errorf("timeline submissions = %+v", subs)
	}
}

// A rejected load accepts no batch, and still has to show what was decided.
func TestProjectTaskRecapShowsTheSubmissionWhenItTouchedNoRowOfTheEntity(t *testing.T) {
	cfg := OrgConfig{
		Jobs: OrderedObject{
			Keys: []string{"j"},
			Values: map[string]any{
				"j": Job{Tasks: []TaskConfig{{
					"id":     "t",
					"recap":  map[string]any{"entity": "batch", "columns": []any{map[string]any{"field": "id"}}},
					"schema": map[string]any{"type": "object", "properties": map[string]any{"outcome": map[string]any{"type": "string", "title": "Outcome"}}},
				}}},
			},
		},
	}
	domain := domainFromKinds(map[string]EntityMap{"load": {"i1": {}}})
	domain.Submissions = []Submission{{
		JobID: "j", TaskID: "t", JobInstanceID: "i1",
		Timestamp: "2026-01-01T10:00:00Z", UserID: "ada",
		Facts:           map[string]any{"outcome": "REJECTED"},
		EntitiesTouched: []EntityTouch{{Op: "patch", Entity: "load", ID: "i1"}},
	}}

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i1"}, TaskRecapPage{})
	if err != nil {
		t.Fatal(err)
	}
	if table.Mode != taskRecapModeSubmission || len(table.Rows) != 1 || table.Rows[0].Cells["outcome"] != "REJECTED" {
		t.Fatalf("table = %#v", table)
	}
}

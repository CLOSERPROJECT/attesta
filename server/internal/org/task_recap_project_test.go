package org

import (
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

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i1"})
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
			Timestamp: "2026-01-01T10:00:00Z", UserID: "ada", UserName: "Ada",
			EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "lot", ID: "L1"}},
			Facts:           map[string]any{"client": "CO"},
		},
		{
			JobID: "j", TaskID: "t", JobInstanceID: "i1",
			Timestamp: "2026-01-01T11:00:00Z", UserID: "bob", UserName: "Bob",
			EntitiesTouched: []EntityTouch{{Op: "patch", Entity: "lot", ID: "L1"}},
			Facts:           map[string]any{"netWeight": 50.0},
		},
	}

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i1"})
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

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "L1"})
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

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "weigh", JobInstanceID: "L1"})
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

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "truck-a"})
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

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i"})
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

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i1"})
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

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i"})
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

func TestTaskRecapTablePaged(t *testing.T) {
	rows := make([]TaskRecapRow, 25)
	for i := range rows {
		rows[i] = TaskRecapRow{Key: string(rune('a' + i))}
	}
	full := TaskRecapTable{Mode: taskRecapModeSubmission, Rows: rows}

	all := full.Paged(TaskRecapPage{})
	if all.Total != 25 || all.Offset != 0 || len(all.Rows) != 25 {
		t.Fatalf("unpaged = total %d offset %d rows %d", all.Total, all.Offset, len(all.Rows))
	}

	cases := []struct {
		name       string
		page       TaskRecapPage
		wantOffset int
		wantLen    int
		wantFirst  string
	}{
		{"first", TaskRecapPage{Limit: 7}, 0, 7, "a"},
		{"middle", TaskRecapPage{Limit: 7, Offset: 7}, 7, 7, "h"},
		{"partial last", TaskRecapPage{Limit: 7, Offset: 21}, 21, 4, "v"},
		{"past end clamps to last page", TaskRecapPage{Limit: 7, Offset: 40}, 21, 4, "v"},
		{"negative offset", TaskRecapPage{Limit: 7, Offset: -3}, 0, 7, "a"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := full.Paged(tc.page)
			if got.Total != 25 || got.Offset != tc.wantOffset || len(got.Rows) != tc.wantLen || got.Rows[0].Key != tc.wantFirst {
				t.Fatalf("got total %d offset %d rows %d first %q", got.Total, got.Offset, len(got.Rows), got.Rows[0].Key)
			}
		})
	}

	empty := TaskRecapTable{Rows: []TaskRecapRow{}}.Paged(TaskRecapPage{Limit: 7, Offset: 7})
	if empty.Total != 0 || empty.Offset != 0 || empty.Rows == nil || len(empty.Rows) != 0 {
		t.Fatalf("empty = %#v", empty)
	}
}

func TestProjectTaskRecapFormatAndGroupByCatalogOrder(t *testing.T) {
	cfg := OrgConfig{
		Catalogs: map[string]any{
			"materials": []any{
				map[string]any{"key": "glass", "label": "Glass", "color": "cyan"},
				map[string]any{"key": "plastic", "label": "Plastic", "color": "orange"},
				map[string]any{"key": "alu", "label": "Aluminium", "color": "teal"},
			},
		},
		Jobs: OrderedObject{
			Keys: []string{"j"},
			Values: map[string]any{
				"j": Job{Tasks: []TaskConfig{{
					"id":     "t",
					"submit": "many",
					"recap": map[string]any{
						"entity":  "container",
						"groupBy": "material",
						"columns": []any{
							map[string]any{"field": "id", "title": "Id"},
							map[string]any{"field": "material", "title": "Material", "labelsFrom": "materials"},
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

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i1"})
	if err != nil {
		t.Fatal(err)
	}
	if table.GroupBy != "material" {
		t.Fatalf("groupBy = %q", table.GroupBy)
	}
	wantGroups := []TaskRecapGroup{
		{Key: "glass", Label: "Glass", Count: 1, Palette: "cyan"},
		{Key: "plastic", Label: "Plastic", Count: 2, Palette: "orange"},
		{Key: "alu", Label: "Aluminium", Count: 1, Palette: "teal"},
		{Key: "zzUnknown", Label: "zzUnknown", Count: 1},
		{Key: "", Label: "—", Count: 1},
	}
	if len(table.Groups) != len(wantGroups) {
		t.Fatalf("groups = %#v", table.Groups)
	}
	for i, want := range wantGroups {
		if table.Groups[i] != want {
			t.Fatalf("groups[%d] = %#v, want %#v", i, table.Groups[i], want)
		}
	}
	incompleteCol := columnByKey(table.Columns, "incomplete")
	if incompleteCol == nil || incompleteCol.Format != taskRecapFormatCheck {
		t.Fatalf("incomplete format = %#v", incompleteCol)
	}
	wantKeys := []string{"C-glass", "C-plastic-early", "C-plastic-late", "C-alu", "C-unknown", "C-empty"}
	if len(table.Rows) != len(wantKeys) {
		t.Fatalf("rows = %#v", table.Rows)
	}
	for i, want := range wantKeys {
		if table.Rows[i].Key != want {
			t.Fatalf("row[%d] = %q, want %q (full=%#v)", i, table.Rows[i].Key, want, rowKeys(table.Rows))
		}
	}
	if table.Rows[0].Cells["material"] != "Glass" {
		t.Fatalf("labeled group cell = %#v", table.Rows[0].Cells["material"])
	}
	if table.Rows[1].Cells["incomplete"] != true {
		t.Fatalf("bool cell kept on wire = %#v", table.Rows[1].Cells["incomplete"])
	}
	if table.Rows[0].Cells["incomplete"] != false {
		t.Fatalf("false still present for SPA = %#v", table.Rows[0].Cells["incomplete"])
	}

	// Default active group = first present catalog key; page after filter.
	paged := table.FilteredByGroup(nil).Paged(TaskRecapPage{Limit: 7})
	if paged.Group == nil || *paged.Group != "glass" {
		t.Fatalf("default group = %#v", paged.Group)
	}
	if paged.Total != 1 || len(paged.Rows) != 1 || paged.Rows[0].Key != "C-glass" {
		t.Fatalf("default filter page = total=%d rows=%#v", paged.Total, rowKeys(paged.Rows))
	}
	plastic := "plastic"
	plasticPage := table.FilteredByGroup(&plastic).Paged(TaskRecapPage{Limit: 1, Offset: 1})
	if plasticPage.Group == nil || *plasticPage.Group != "plastic" || plasticPage.Total != 2 {
		t.Fatalf("plastic filter = group=%#v total=%d", plasticPage.Group, plasticPage.Total)
	}
	if len(plasticPage.Rows) != 1 || plasticPage.Rows[0].Key != "C-plastic-late" {
		t.Fatalf("plastic page 2 = %#v", rowKeys(plasticPage.Rows))
	}
	// Tab counts stay full-group size after page filter (not the current page length).
	if len(plasticPage.Groups) != len(wantGroups) {
		t.Fatalf("paged groups = %#v", plasticPage.Groups)
	}
	for i, want := range wantGroups {
		if plasticPage.Groups[i] != want {
			t.Fatalf("paged groups[%d] = %#v, want %#v", i, plasticPage.Groups[i], want)
		}
	}
	unknown := "nope"
	clamped := table.FilteredByGroup(&unknown)
	if clamped.Group == nil || *clamped.Group != "glass" {
		t.Fatalf("unknown group clamps to first, got %#v", clamped.Group)
	}
}

func TestProjectTaskRecapOnceStripsGroupByTouchOrder(t *testing.T) {
	cfg := OrgConfig{
		Catalogs: map[string]any{
			"materials": []any{
				map[string]any{"key": "glass", "label": "Glass"},
				map[string]any{"key": "plastic", "label": "Plastic"},
				map[string]any{"key": "alu", "label": "Aluminium"},
			},
		},
		Jobs: OrderedObject{
			Keys: []string{"j"},
			Values: map[string]any{
				"j": Job{Tasks: []TaskConfig{{
					"id": "t",
					// submit defaults to once — groupBy must not catalog-reorder.
					"recap": map[string]any{
						"entity":  "container",
						"groupBy": "material",
						"columns": []any{
							map[string]any{"field": "id", "title": "Id"},
							map[string]any{"field": "material", "title": "Material", "labelsFrom": "materials"},
						},
					},
				}}},
			},
		},
	}
	domain := domainFromKinds(map[string]EntityMap{
		"container": {
			"C-plastic-late":  {"material": "plastic"},
			"C-alu":           {"material": "alu"},
			"C-glass":         {"material": "glass"},
			"C-plastic-early": {"material": "plastic"},
		},
	})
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
	}

	table, err := ProjectTaskRecap(cfg, domain, SubmissionAddress{JobID: "j", TaskID: "t", JobInstanceID: "i1"})
	if err != nil {
		t.Fatal(err)
	}
	if table.GroupBy != "" {
		t.Fatalf("once must strip groupBy, got %q", table.GroupBy)
	}
	// Newest-first timestamp order (not catalog material order).
	wantKeys := []string{"C-plastic-late", "C-plastic-early", "C-glass", "C-alu"}
	if len(table.Rows) != len(wantKeys) {
		t.Fatalf("rows = %#v", table.Rows)
	}
	for i, want := range wantKeys {
		if table.Rows[i].Key != want {
			t.Fatalf("row[%d] = %q, want %q (full=%#v)", i, table.Rows[i].Key, want, rowKeys(table.Rows))
		}
	}
}

func rowKeys(rows []TaskRecapRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Key
	}
	return out
}

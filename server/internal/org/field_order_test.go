package org

import (
	"encoding/json"
	"reflect"
	"testing"
)

const fieldOrderConfig = `
id: order
org: synth
timezone: Europe/Rome
stream:
  key: order
  title: Order
  description: d
  steps:
    - job: j
  instance:
    job: j
steps:
  j:
    repeatable: true
    instanceId: $.zulu
    label: $.zulu
    substeps:
      - id: plain
        schema:
          type: object
          properties:
            zulu: {type: string}
            alpha: {type: string}
            nested:
              type: object
              properties:
                yankee: {type: string}
                bravo: {type: string}
            rows:
              type: array
              items:
                type: object
                properties:
                  xray: {type: string}
                  charlie: {type: string}
            byId:
              type: object
              additionalProperties:
                type: object
                properties:
                  whiskey: {type: string}
                  delta: {type: string}
        uiSchema:
          alpha:
            ui:components: {textWidget: textareaWidget}
      - id: explicit
        schema:
          type: object
          properties:
            zulu: {type: string}
            alpha: {type: string}
        uiSchema:
          ui:options:
            layout: cols-2
            order: [alpha, zulu]
      - id: conditional
        schema:
          type: object
          properties:
            zulu: {type: string}
            alpha: {type: string}
          dependencies:
            zulu:
              oneOf:
                - properties:
                    zulu: {enum: [a]}
                - properties:
                    zulu: {enum: [b]}
                    mike: {type: string}
      - id: chromed
        schema:
          type: object
          properties:
            zulu: {type: string}
            alpha: {type: string}
        chrome:
          early: {kind: readonly, before: zulu, expr: '1'}
          late: {kind: readonly, after: zulu, expr: '1'}
          tail: {kind: readonly, expr: '1'}
`

func fieldOrderUi(t *testing.T, cfg OrgConfig, taskID string) (map[string]any, map[string]any) {
	t.Helper()
	val, _ := cfg.Jobs.Get("j")
	job, _ := AsJob(val)
	task, ok := TaskByID(job.Tasks, taskID)
	if !ok {
		t.Fatalf("task %s missing", taskID)
	}
	schema, _ := task["schema"].(map[string]any)
	ui, _ := task["uiSchema"].(map[string]any)
	if chrome := readChromeRules(task); len(chrome) > 0 {
		raw, _ := task["chrome"].(map[string]any)
		schema, ui = mergeChromeIntoSchemas(schema, ui, chrome, raw)
	}
	return schema, ui
}

func orderAt(t *testing.T, ui map[string]any, path ...string) []any {
	t.Helper()
	for _, key := range path {
		ui, _ = ui[key].(map[string]any)
	}
	opts, _ := ui["ui:options"].(map[string]any)
	order, _ := opts["order"].([]any)
	return order
}

func TestParseOrgConfigKeepsAuthoredFieldOrder(t *testing.T) {
	parsed, err := ParseOrgConfigYAML([]byte(fieldOrderConfig))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(parsed)
	if err != nil {
		t.Fatal(err)
	}
	var stored OrgConfig
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}

	for name, cfg := range map[string]OrgConfig{"parsed": parsed, "stored": stored} {
		t.Run(name, func(t *testing.T) {
			check := func(task string, want []any, path ...string) {
				t.Helper()
				_, ui := fieldOrderUi(t, cfg, task)
				if got := orderAt(t, ui, path...); !reflect.DeepEqual(got, want) {
					t.Errorf("%s %v order = %v, want %v", task, path, got, want)
				}
			}
			check("plain", []any{"zulu", "alpha", "nested", "rows", "byId", "*"})
			check("plain", []any{"yankee", "bravo", "*"}, "nested")
			check("plain", []any{"xray", "charlie", "*"}, "rows", "items")
			check("plain", []any{"whiskey", "delta", "*"}, "byId", "additionalProperties")
			check("explicit", []any{"alpha", "zulu"})
			check("conditional", []any{"zulu", "mike", "alpha", "*"})
			check("chromed", []any{"early", "zulu", "late", "alpha", "*", "tail"})

			_, ui := fieldOrderUi(t, cfg, "plain")
			alpha, _ := ui["alpha"].(map[string]any)
			if alpha["ui:components"] == nil {
				t.Errorf("authored uiSchema lost: %#v", alpha)
			}
			_, ui = fieldOrderUi(t, cfg, "explicit")
			opts, _ := ui["ui:options"].(map[string]any)
			if opts["layout"] != "cols-2" {
				t.Errorf("authored ui:options lost: %#v", opts)
			}
		})
	}
}

func TestSubmissionRecapColumnsFollowFieldOrder(t *testing.T) {
	leaf := TaskConfig{
		"id":       "t",
		"uiSchema": map[string]any{"ui:options": map[string]any{"order": []any{"c", "a", "*"}}},
	}
	table := projectSubmissionRecap(leaf, nil, []Submission{
		{Timestamp: "t1", Facts: map[string]any{"d": 1, "a": 1}},
		{Timestamp: "t2", Facts: map[string]any{"b": 1, "c": 1}},
	})
	var keys []string
	for _, col := range table.Columns {
		keys = append(keys, col.Key)
	}
	if want := []string{"c", "a", "d", "b"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("columns = %v, want %v", keys, want)
	}
}

func TestSubmissionRecapOrdersNestedProperties(t *testing.T) {
	cfg, err := ParseOrgConfigYAML([]byte(fieldOrderConfig))
	if err != nil {
		t.Fatal(err)
	}
	job, _ := AsJob(cfg.Jobs.Values["j"])
	leaf, _ := TaskByID(job.Tasks, "plain")
	rows := nodeAt(t, leaf, "schema/properties/rows/items/properties")
	rows["xray"] = map[string]any{"type": "object", "properties": map[string]any{"b": map[string]any{}, "a": map[string]any{}}}
	rows["unlisted"] = map[string]any{}
	nodeAt(t, leaf, "uiSchema/rows/items")["xray"] = map[string]any{uiOptionsKey: map[string]any{orderKey: []any{"b", "a"}}}

	facts := map[string]any{"zulu": "x", "nested": map[string]any{}, "rows": []any{}, "undeclared": map[string]any{"a": 1}}
	table := projectSubmissionRecap(leaf, nil, []Submission{{Timestamp: "t", Facts: facts}})
	got := map[string][]string{}
	for _, col := range table.Columns {
		got[col.Key] = col.Order
	}
	want := map[string][]string{
		"zulu": nil, "undeclared": nil,
		"nested": {"yankee", "bravo"},
		"rows":   {"xray", "xray.b", "xray.a", "charlie", "unlisted"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

const fieldOrderIndirectConfig = `
id: order
org: synth
timezone: Europe/Rome
stream:
  key: order
  title: Order
  description: d
  steps:
    - job: j
  instance:
    job: j
steps:
  j:
    repeatable: true
    instanceId: $.zulu
    label: $.zulu
    substeps:
      - id: anchors
        schema: &shared
          type: object
          properties: &sharedProps
            zulu: {type: string}
            alpha: {type: string}
      - id: aliasSchema
        schema: *shared
      - id: aliasProps
        schema:
          type: object
          properties:
            nested:
              type: object
              properties: *sharedProps
      - id: merged
        schema:
          type: object
          properties:
            yankee: {type: string}
            <<: *sharedProps
            bravo: {type: string}
            alpha: {type: number}
      - id: mergedList
        schema:
          type: object
          properties:
            <<: [{yankee: {type: string}, bravo: {type: string}}, *sharedProps, {bravo: {type: number}}]
      - id: mergedSchema
        schema:
          <<: *shared
      - id: revealed
        schema:
          type: object
          properties:
            zulu: {type: string}
          dependencies:
            zulu:
              oneOf:
                - properties:
                    mike:
                      type: object
                      properties:
                        yankee: {type: string}
                        bravo: {type: string}
      - id: combined
        schema:
          type: object
          properties:
            zulu: {type: string}
          allOf:
            - if: {properties: {zulu: {const: a}}}
              then:
                properties:
                  yankee: {type: string}
                  bravo: {type: string}
              else:
                properties:
                  xray: {type: string}
          anyOf:
            - properties: {whiskey: {type: string}}
          oneOf:
            - properties:
                delta:
                  type: object
                  properties:
                    victor: {type: string}
                    echo: {type: string}
`

func TestParseOrgConfigKeepsFieldOrderThroughIndirection(t *testing.T) {
	cfg, err := ParseOrgConfigYAML([]byte(fieldOrderIndirectConfig))
	if err != nil {
		t.Fatal(err)
	}
	check := func(task string, want []any, path ...string) {
		t.Helper()
		_, ui := fieldOrderUi(t, cfg, task)
		if got := orderAt(t, ui, path...); !reflect.DeepEqual(got, want) {
			t.Errorf("%s %v order = %v, want %v", task, path, got, want)
		}
	}
	check("aliasSchema", []any{"zulu", "alpha", "*"})
	check("aliasProps", []any{"zulu", "alpha", "*"}, "nested")
	// Merged keys sit where `<<` is written; a key also written out keeps its own place.
	check("merged", []any{"yankee", "zulu", "bravo", "alpha", "*"})
	// Of two merge sources naming a key, the earlier one places it.
	check("mergedList", []any{"yankee", "bravo", "zulu", "alpha", "*"})
	check("mergedSchema", []any{"zulu", "alpha", "*"})
	check("revealed", []any{"yankee", "bravo", "*"}, "mike")
	check("combined", []any{"zulu", "yankee", "bravo", "xray", "whiskey", "delta", "*"})
	check("combined", []any{"victor", "echo", "*"}, "delta")
}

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
    label: $instance.id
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

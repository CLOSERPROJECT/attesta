package org

import (
	"fmt"
	"strings"
)

// TaskConfig is one authored leaf Task under a Job. Wire JSON/YAML require
// unique "id"; remaining keys are the payload (roles, schema, onSubmit, …).
type TaskConfig map[string]any

// ID returns the authored Task id, or "" if missing/invalid.
func (t TaskConfig) ID() string {
	if t == nil {
		return ""
	}
	id, _ := t["id"].(string)
	return id
}

// OrderedTaskIDs returns Task ids in authored order.
func OrderedTaskIDs(tasks []TaskConfig) []string {
	out := make([]string, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, t.ID())
	}
	return out
}

// TaskByID finds a Task by id in authored order.
func TaskByID(tasks []TaskConfig, id string) (TaskConfig, bool) {
	for _, t := range tasks {
		if t.ID() == id {
			return t, true
		}
	}
	return nil, false
}

func validateTaskConfigs(tasks []TaskConfig) error {
	return validateTaskConfigsAt(tasks, "tasks")
}

func validateTaskConfigsAt(tasks []TaskConfig, path string) error {
	seen := make(map[string]struct{}, len(tasks))
	for i, t := range tasks {
		id := t.ID()
		prefix := fmt.Sprintf("%s[%d]", path, i)
		if id == "" {
			return fmt.Errorf("%s: id required", prefix)
		}
		if _, dup := seen[id]; dup {
			return fmt.Errorf("%s: duplicate id %q", path, id)
		}
		seen[id] = struct{}{}

		if err := rejectGroupAuthoring(t, prefix); err != nil {
			return err
		}
		if err := rejectUnlockFrom(t, prefix); err != nil {
			return err
		}
		if err := validateTaskSubmit(t, prefix); err != nil {
			return err
		}
		if err := validateTaskDoneWhen(t, prefix); err != nil {
			return err
		}
		if err := validateTaskBlockedReason(t, prefix); err != nil {
			return err
		}
	}
	return nil
}

func validateTaskBlockedReason(t TaskConfig, prefix string) error {
	if t == nil {
		return nil
	}
	raw, ok := t["blockedReason"]
	if !ok || raw == nil {
		return nil
	}
	expr, ok := raw.(string)
	if !ok {
		return fmt.Errorf("%s %q: blockedReason must be a string expression", prefix, t.ID())
	}
	if err := compileCheckExpr(fmt.Sprintf("%s %q: blockedReason", prefix, t.ID()), expr); err != nil {
		return err
	}
	return nil
}

// rejectGroupAuthoring fails closed on kind:group and group-only keys.
func rejectGroupAuthoring(t TaskConfig, prefix string) error {
	if t == nil {
		return nil
	}
	id := t.ID()
	if kind, _ := t["kind"].(string); kind == "group" {
		return fmt.Errorf("%s %q: kind %q is not supported", prefix, id, kind)
	}
	for _, key := range []string{
		"closeRequiresChildSubmission",
		"closeLabel",
		"instanceLabelEntity",
	} {
		if _, ok := t[key]; ok {
			return fmt.Errorf("%s %q: %s is not supported", prefix, id, key)
		}
	}
	if _, ok := t["tasks"]; ok {
		return fmt.Errorf("%s %q: nested tasks are not supported", prefix, id)
	}
	if _, ok := t["substeps"]; ok {
		return fmt.Errorf("%s %q: nested tasks are not supported", prefix, id)
	}
	return nil
}

const (
	submitOnce = "once"
	submitMany = "many"
)

// taskSubmit returns authored submit cardinality: once (default) or many.
func taskSubmit(t TaskConfig) string {
	if t == nil {
		return submitOnce
	}
	raw, ok := t["submit"]
	if !ok || raw == nil {
		return submitOnce
	}
	s, ok := raw.(string)
	if !ok {
		return submitOnce
	}
	switch s {
	case submitMany:
		return submitMany
	default:
		return submitOnce
	}
}

func taskSubmitMany(t TaskConfig) bool {
	return taskSubmit(t) == submitMany
}

// TaskSubmitMany reports whether the Task allows repeated commits (submit: many).
func TaskSubmitMany(t TaskConfig) bool {
	return taskSubmitMany(t)
}

// RecapSpec is the optional Task-level recap projection over a Domain entity kind.
type RecapSpec struct {
	Entity  string
	Columns []RecapColumn
}

// ScopeSpec is the optional Task-level tab selector over a catalog: the active key
// filters the recap and fills (and hides) the form field Field.
type ScopeSpec struct {
	Field string `json:"field"`
	From  string `json:"from"`
}

var taskScopeKeys = map[string]struct{}{"field": {}, "from": {}}

// taskScope reads the optional authored scope block. Missing → nil, nil.
// Present but malformed → error (caller adds path prefix).
func taskScope(t TaskConfig) (*ScopeSpec, error) {
	if t == nil {
		return nil, nil
	}
	raw, ok := t["scope"]
	if !ok || raw == nil {
		return nil, nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("scope must be an object")
	}
	for k := range m {
		if _, allowed := taskScopeKeys[k]; !allowed {
			return nil, fmt.Errorf("scope: unknown key %q", k)
		}
	}
	field, _ := m["field"].(string)
	field = strings.TrimSpace(field)
	if field == "" {
		return nil, fmt.Errorf("scope.field is required")
	}
	from, _ := m["from"].(string)
	from = strings.TrimSpace(from)
	if from == "" {
		return nil, fmt.Errorf("scope.from is required")
	}
	return &ScopeSpec{Field: field, From: from}, nil
}

// RecapColumn is one recap table column; Title is optional display override.
// Format is an optional presentation hint (v1: "check" only).
type RecapColumn struct {
	Field      string
	Title      string
	LabelsFrom string
	Format     string
}

const taskRecapFormatCheck = "check"

var taskRecapKeys = map[string]struct{}{"entity": {}, "columns": {}}

var taskRecapColumnKeys = map[string]struct{}{
	"field": {}, "title": {}, "labelsFrom": {}, "format": {},
}

// taskRecap reads the optional authored recap block. Missing or empty → nil, nil.
// Present but malformed → error (caller adds path prefix).
func taskRecap(t TaskConfig) (*RecapSpec, error) {
	if t == nil {
		return nil, nil
	}
	raw, ok := t["recap"]
	if !ok || raw == nil {
		return nil, nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("recap must be an object")
	}
	if len(m) == 0 {
		return nil, nil
	}
	for k := range m {
		if _, allowed := taskRecapKeys[k]; !allowed {
			if k == "groupBy" {
				return nil, fmt.Errorf("recap.groupBy is rejected; author scope on the Task")
			}
			return nil, fmt.Errorf("recap: unknown key %q", k)
		}
	}
	entity, _ := m["entity"].(string)
	entity = strings.TrimSpace(entity)

	var columns []RecapColumn
	if colsRaw, hasCols := m["columns"]; hasCols && colsRaw != nil {
		list, ok := colsRaw.([]any)
		if !ok {
			return nil, fmt.Errorf("recap.columns must be a list")
		}
		columns = make([]RecapColumn, 0, len(list))
		for i, item := range list {
			cm, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("recap.columns[%d] must be an object", i)
			}
			for k := range cm {
				if _, allowed := taskRecapColumnKeys[k]; !allowed {
					return nil, fmt.Errorf("recap.columns[%d]: unknown key %q", i, k)
				}
			}
			field, _ := cm["field"].(string)
			field = strings.TrimSpace(field)
			if field == "" {
				return nil, fmt.Errorf("recap.columns[%d].field is required", i)
			}
			title, _ := cm["title"].(string)
			col := RecapColumn{Field: field, Title: strings.TrimSpace(title)}
			if rawLabels, hasLabels := cm["labelsFrom"]; hasLabels && rawLabels != nil {
				labelsFrom, ok := rawLabels.(string)
				labelsFrom = strings.TrimSpace(labelsFrom)
				if !ok || labelsFrom == "" {
					return nil, fmt.Errorf("recap.columns[%d].labelsFrom must be a non-empty catalog id", i)
				}
				col.LabelsFrom = labelsFrom
			}
			if rawFormat, hasFormat := cm["format"]; hasFormat && rawFormat != nil {
				format, ok := rawFormat.(string)
				format = strings.TrimSpace(format)
				if !ok || format == "" {
					return nil, fmt.Errorf("recap.columns[%d].format must be a non-empty string", i)
				}
				col.Format = format
			}
			columns = append(columns, col)
		}
	}

	return &RecapSpec{Entity: entity, Columns: columns}, nil
}

func validateTaskSubmit(t TaskConfig, prefix string) error {
	raw, present := t["submit"]
	if !present {
		return nil
	}
	id := t.ID()
	s, ok := raw.(string)
	if !ok {
		return fmt.Errorf("%s %q: submit must be %q or %q", prefix, id, submitOnce, submitMany)
	}
	switch s {
	case submitOnce, submitMany:
		return nil
	default:
		return fmt.Errorf("%s %q: submit must be %q or %q", prefix, id, submitOnce, submitMany)
	}
}

// rejectUnlockFrom fails closed on authored unlockFrom (Unlock removed; use readyWhen).
func rejectUnlockFrom(t TaskConfig, prefix string) error {
	if t == nil {
		return nil
	}
	if _, ok := t["unlockFrom"]; ok {
		return fmt.Errorf("%s %q: unlockFrom is not supported", prefix, t.ID())
	}
	return nil
}

const (
	commitNavAdvance  = "advance"
	commitNavHome     = "home"
	commitNavOverview = "overview"
	commitNavStay     = "stay"
)

func taskOnCommit(task map[string]any) map[string]any {
	if task == nil {
		return nil
	}
	on, _ := task["onCommit"].(map[string]any)
	return on
}

// taskCommitNavigation reads onCommit.navigation; omit or unknown ⇒ advance.
func taskCommitNavigation(task map[string]any) string {
	on := taskOnCommit(task)
	if on == nil {
		return commitNavAdvance
	}
	nav, _ := on["navigation"].(string)
	switch nav {
	case commitNavHome, commitNavOverview, commitNavStay, commitNavAdvance:
		return nav
	default:
		return commitNavAdvance
	}
}

// taskAdvanceTarget reads onCommit.advanceTarget; omit ⇒ true.
func taskAdvanceTarget(task map[string]any) bool {
	on := taskOnCommit(task)
	if on == nil {
		return true
	}
	raw, ok := on["advanceTarget"]
	if !ok {
		return true
	}
	b, ok := raw.(bool)
	if !ok {
		return true
	}
	return b
}

func decodeTaskConfigList(raw any) []TaskConfig {
	switch list := raw.(type) {
	case []TaskConfig:
		out := make([]TaskConfig, len(list))
		copy(out, list)
		return out
	case []any:
		out := make([]TaskConfig, 0, len(list))
		for _, item := range list {
			if tc := asTaskConfig(item); tc != nil {
				out = append(out, tc)
			}
		}
		return out
	default:
		return nil
	}
}

func asTaskConfig(v any) TaskConfig {
	switch t := v.(type) {
	case TaskConfig:
		return t
	case map[string]any:
		return TaskConfig(t)
	default:
		return nil
	}
}

func taskPayload(task any) map[string]any {
	switch t := task.(type) {
	case TaskConfig:
		return map[string]any(t)
	case map[string]any:
		return t
	default:
		return nil
	}
}

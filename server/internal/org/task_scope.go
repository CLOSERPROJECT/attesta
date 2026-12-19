package org

import (
	"fmt"
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/palette"
)

type TaskScope struct {
	Field string `json:"field"`
	From  string `json:"from"`
}

// The form bundle and the Recap share ScopeOption so both render identical tabs.
// Palette is empty when the catalog color is invalid.
type ScopeOption struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Palette string `json:"palette,omitempty"`
}

// Count is taken before the Scope filter and paging.
type TaskRecapScopeOption struct {
	ScopeOption
	Count int `json:"count"`
}

// Zero-count keys are kept so a new key can receive its first row.
type TaskRecapScope struct {
	Field   string                 `json:"field"`
	Active  string                 `json:"active"`
	Options []TaskRecapScopeOption `json:"options"`
}

// TaskFormScope carries the scope tabs so /app paints them before the Recap lands;
// the Recap overlays counts by key.
type TaskFormScope struct {
	Field   string        `json:"field"`
	Options []ScopeOption `json:"options"`
}

var taskScopeKeys = map[string]struct{}{"field": {}, "from": {}}

// parseTaskScope returns nil, nil when the Task has no scope block.
// A malformed block is an error without path prefix (caller adds it).
func parseTaskScope(t TaskConfig) (*TaskScope, error) {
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
	return &TaskScope{Field: field, From: from}, nil
}

// validateTaskScope checks the optional Task scope against the Task schema,
// the catalog, and (when the Task has a recap) the recap entity's facts.
func validateTaskScope(t TaskConfig, prefix string, fieldsByKind map[string][]string, catalogs map[string]any) error {
	scope, err := parseTaskScope(t)
	if err != nil {
		return fmt.Errorf("%s %q: %w", prefix, t.ID(), err)
	}
	if scope == nil {
		return nil
	}
	id := t.ID()
	if !taskSubmitMany(t) {
		return fmt.Errorf("%s %q: scope is not allowed when submit is once", prefix, id)
	}
	if _, _, err := resolveEnumCatalog(scope.From, catalogs); err != nil {
		return fmt.Errorf("%s %q: scope.from: %w", prefix, id, err)
	}
	schema, _ := taskPayload(t)["schema"].(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	if _, ok := props[scope.Field]; !ok {
		return fmt.Errorf("%s %q: scope.field %q is not a property of schema", prefix, id, scope.Field)
	}
	if !schemaRequires(schema, scope.Field) {
		return fmt.Errorf("%s %q: scope.field %q must be listed in schema.required", prefix, id, scope.Field)
	}
	spec, err := taskRecap(t)
	if err != nil || spec == nil {
		return nil
	}
	if !slices.Contains(fieldsByKind[spec.Entity], scope.Field) {
		return fmt.Errorf("%s %q: scope.field %q not a fact of domain.entities.%s", prefix, id, scope.Field, spec.Entity)
	}
	for i, col := range spec.Columns {
		if col.Field == scope.Field {
			return fmt.Errorf("%s %q: recap.columns[%d].field %q duplicates scope.field", prefix, id, i, col.Field)
		}
	}
	return nil
}

func schemaRequires(schema map[string]any, field string) bool {
	switch req := schema["required"].(type) {
	case []any:
		for _, r := range req {
			if s, _ := r.(string); s == field {
				return true
			}
		}
	case []string:
		return slices.Contains(req, field)
	}
	return false
}

func (s TaskScope) options(catalogs map[string]any) ([]ScopeOption, error) {
	keys, labels, err := resolveEnumCatalog(s.From, catalogs)
	if err != nil {
		return nil, err
	}
	palettes := catalogRowPalettes(s.From, catalogs)
	options := make([]ScopeOption, len(keys))
	for i, key := range keys {
		options[i] = ScopeOption{Key: key, Label: labels[i], Palette: palettes[key]}
	}
	return options, nil
}

func (s TaskScope) formScope(catalogs map[string]any) (*TaskFormScope, error) {
	options, err := s.options(catalogs)
	if err != nil {
		return nil, err
	}
	return &TaskFormScope{Field: s.Field, Options: options}, nil
}

func (s TaskScope) keyOf(facts map[string]any) string {
	v, has := facts[s.Field]
	if !has || v == nil {
		return ""
	}
	if str, ok := v.(string); ok {
		return str
	}
	return fmt.Sprint(v)
}

// narrow counts rows by scope key before any filtering, then keeps only the
// active key's rows in input order. Active is requested when it is a catalog
// key, otherwise the first key. An unresolvable catalog (validated at load)
// yields nil and the rows unchanged.
func (s TaskScope) narrow(rows []TaskRecapRow, catalogs map[string]any, requested string) (*TaskRecapScope, []TaskRecapRow) {
	base, err := s.options(catalogs)
	if err != nil {
		return nil, rows
	}
	counts := make(map[string]int, len(base))
	for _, row := range rows {
		counts[row.scopeKey]++
	}
	options := make([]TaskRecapScopeOption, len(base))
	for i, o := range base {
		options[i] = TaskRecapScopeOption{ScopeOption: o, Count: counts[o.Key]}
	}
	return (&TaskRecapScope{Field: s.Field, Options: options}).activate(rows, requested)
}

// activate resolves the active key and drops other keys' rows; a scope
// without options leaves rows untouched.
func (s *TaskRecapScope) activate(rows []TaskRecapRow, requested string) (*TaskRecapScope, []TaskRecapRow) {
	scope := *s
	if len(scope.Options) == 0 {
		return &scope, rows
	}
	scope.Active = scope.Options[0].Key
	for _, o := range scope.Options {
		if o.Key == requested {
			scope.Active = o.Key
			break
		}
	}
	kept := make([]TaskRecapRow, 0, len(rows))
	for _, row := range rows {
		if row.scopeKey == scope.Active {
			kept = append(kept, row)
		}
	}
	return &scope, kept
}

// Append rows are ignored.
func catalogRowPalettes(spec any, catalogs map[string]any) map[string]string {
	catalogName := ""
	switch v := spec.(type) {
	case string:
		catalogName = v
	case map[string]any:
		catalogName, _ = v["from"].(string)
	default:
		return nil
	}
	if catalogName == "" {
		return nil
	}
	raw, ok := catalogs[catalogName]
	if !ok {
		return nil
	}
	rows, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make(map[string]string)
	for _, item := range rows {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}
		key, _ := row["key"].(string)
		if key == "" {
			continue
		}
		color, _ := row["color"].(string)
		if palette.Valid(color) {
			out[key] = color
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

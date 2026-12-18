package org

import (
	"fmt"
	"sort"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/palette"
)

const (
	taskRecapModeEntity     = "entity"
	taskRecapModeSubmission = "submission"
)

// ScopeOption is one catalog entry of a Task scope, shared by the form bundle
// and the Recap so both render identical tabs.
// Palette is a role-palette name when the catalog row has a valid color.
type ScopeOption struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Palette string `json:"palette,omitempty"`
}

// TaskRecapScopeOption adds Count: the number of recap entities carrying the key,
// before the scope filter and paging.
type TaskRecapScopeOption struct {
	ScopeOption
	Count int `json:"count"`
}

// TaskRecapScope is the scope tab state: the whole catalog in catalog order
// (zero counts included, so a new key can receive its first entity) and the active key.
type TaskRecapScope struct {
	Field   string                 `json:"field"`
	Active  string                 `json:"active"`
	Options []TaskRecapScopeOption `json:"options"`
}

// TaskRecapTable is the server-projected overview table for one Submission address.
// Rows are newest-first and may be one page of the full table: Total counts
// every row and Offset is the index of Rows[0] within it.
type TaskRecapTable struct {
	Mode    string          `json:"mode"` // "entity" | "submission"
	Scope   *TaskRecapScope `json:"scope,omitempty"`
	Columns []TaskRecapCol  `json:"columns"`
	Rows    []TaskRecapRow  `json:"rows"`
	Total   int             `json:"total"`
	Offset  int             `json:"offset"`
}

// TaskRecapPage selects a window of TaskRecapTable rows. Limit 0 = every row.
// Scope is the requested raw catalog key; nil, empty or unknown means the first catalog key.
type TaskRecapPage struct {
	Limit  int
	Offset int
	Scope  *string
}

// Paged slices t.Rows to p and sets Total. An Offset past the end clamps to
// the last page so a shrunk table still paints rows.
func (t TaskRecapTable) Paged(p TaskRecapPage) TaskRecapTable {
	total := len(t.Rows)
	t.Total = total
	t.Offset = 0
	if p.Limit <= 0 {
		return t
	}
	offset := max(p.Offset, 0)
	if offset >= total && total > 0 {
		offset = (total - 1) / p.Limit * p.Limit
	}
	end := min(offset+p.Limit, total)
	if offset >= end {
		t.Rows = []TaskRecapRow{}
		return t
	}
	t.Rows = t.Rows[offset:end]
	t.Offset = offset
	return t
}

// TaskRecapCol is one table column.
type TaskRecapCol struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Format string `json:"format,omitempty"`
}

// TaskRecapRow is one overview row (entity id or submission timestamp as Key).
type TaskRecapRow struct {
	Key          string         `json:"key"`
	Cells        map[string]any `json:"cells"`
	SubmissionID string         `json:"submissionId"` // Submission.Timestamp of the row's latest touch
	Timestamp    string         `json:"timestamp"`
	UserID       string         `json:"userId"`
	UserName     string         `json:"userName"`
	Links        []HttpLinkItem `json:"links,omitempty"`
	// scopeRaw is the unmapped scope fact (package-private; filter before page).
	scopeRaw string
}

// ProjectTaskRecap builds the overview table for addr from Active Config + Domain.
// Entity mode when the Task authors recap:; otherwise submissions mode.
// Caller attaches LinkStore links; empty matched submissions yield an empty table
// (LoadTaskRecap maps that to ErrNotFound).
func ProjectTaskRecap(cfg OrgConfig, domain Domain, addr SubmissionAddress) (TaskRecapTable, error) {
	addr = addr.normalized()
	if !addr.valid() {
		return TaskRecapTable{}, fmt.Errorf("org: submission address required")
	}

	jobVal, ok := cfg.Jobs.Get(addr.JobID)
	if !ok {
		return TaskRecapTable{}, fmt.Errorf("org: unknown job %q", addr.JobID)
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return TaskRecapTable{}, fmt.Errorf("org: job %q is not a Job", addr.JobID)
	}
	leaf, ok := TaskByID(job.Tasks, addr.TaskID)
	if !ok {
		return TaskRecapTable{}, fmt.Errorf("org: unknown task %q", addr.TaskID)
	}

	matched := submissionsMatching(domain.Submissions, addr)
	sort.Slice(matched, func(i, j int) bool {
		return matched[i].Timestamp < matched[j].Timestamp
	})

	spec, err := taskRecap(leaf)
	if err != nil {
		return TaskRecapTable{}, fmt.Errorf("org: task %q: %w", addr.TaskID, err)
	}
	if spec != nil {
		scope, err := taskScope(leaf)
		if err != nil {
			return TaskRecapTable{}, fmt.Errorf("org: task %q: %w", addr.TaskID, err)
		}
		return projectEntityRecap(*spec, scope, domain, matched, cfg.Catalogs), nil
	}
	return projectSubmissionRecap(leaf, matched), nil
}

func projectEntityRecap(spec RecapSpec, scope *ScopeSpec, domain Domain, matched []Submission, catalogs map[string]any) TaskRecapTable {
	cols := make([]TaskRecapCol, 0, len(spec.Columns))
	labelMaps := make(map[string]map[string]string)
	for _, c := range spec.Columns {
		title := c.Title
		if title == "" {
			if c.Field == taskRecapFieldID {
				title = "Id"
			} else {
				title = c.Field
			}
		}
		cols = append(cols, TaskRecapCol{Key: c.Field, Title: title, Format: c.Format})
		if c.LabelsFrom == "" {
			continue
		}
		keys, labels, err := resolveEnumCatalog(c.LabelsFrom, catalogs)
		if err != nil {
			// ValidateRecapConfig already rejects bad catalogs; leave column unmapped.
			continue
		}
		m := make(map[string]string, len(keys))
		for i, key := range keys {
			m[key] = labels[i]
		}
		labelMaps[c.Field] = m
	}

	type agg struct {
		latest    Submission
		seenTouch bool
	}
	byID := map[string]*agg{}
	order := make([]string, 0)

	for _, sub := range matched {
		for _, touch := range sub.EntitiesTouched {
			if touch.Entity != spec.Entity {
				continue
			}
			id := strings.TrimSpace(touch.ID)
			if id == "" {
				continue
			}
			a, ok := byID[id]
			if !ok {
				a = &agg{}
				byID[id] = a
				order = append(order, id)
			}
			if !a.seenTouch || sub.Timestamp >= a.latest.Timestamp {
				a.latest = sub
				a.seenTouch = true
			}
		}
	}

	kind := domain.Kind(spec.Entity)
	rows := make([]TaskRecapRow, 0, len(order))
	for _, id := range order {
		facts, ok := kind[id]
		if !ok {
			continue
		}
		a := byID[id]
		cells := make(map[string]any, len(spec.Columns))
		for _, c := range spec.Columns {
			if c.Field == taskRecapFieldID {
				cells[taskRecapFieldID] = id
				continue
			}
			v, has := facts[c.Field]
			if !has {
				continue
			}
			if key, ok := v.(string); ok {
				if labels, mapped := labelMaps[c.Field]; mapped {
					if label, hit := labels[key]; hit {
						v = label
					}
				}
			}
			cells[c.Field] = v
		}
		scopeRaw := ""
		if scope != nil {
			scopeRaw = entityScopeRaw(scope.Field, facts)
		}
		rows = append(rows, TaskRecapRow{
			Key:          id,
			Cells:        cells,
			SubmissionID: a.latest.Timestamp,
			Timestamp:    a.latest.Timestamp,
			UserID:       a.latest.UserID,
			UserName:     submissionUserName(a.latest),
			scopeRaw:     scopeRaw,
		})
	}

	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Timestamp != rows[j].Timestamp {
			return rows[i].Timestamp > rows[j].Timestamp
		}
		return rows[i].Key < rows[j].Key
	})

	return TaskRecapTable{
		Mode:    taskRecapModeEntity,
		Scope:   projectRecapScope(scope, rows, catalogs),
		Columns: cols,
		Rows:    rows,
	}
}

// projectRecapScope lists the whole catalog with per-key entity counts.
// Nil when the Task has no scope or its catalog no longer resolves (validated at load).
func projectRecapScope(scope *ScopeSpec, rows []TaskRecapRow, catalogs map[string]any) *TaskRecapScope {
	if scope == nil {
		return nil
	}
	base, err := scopeOptions(scope, catalogs)
	if err != nil {
		return nil
	}
	counts := make(map[string]int, len(base))
	for _, row := range rows {
		counts[row.scopeRaw]++
	}
	options := make([]TaskRecapScopeOption, len(base))
	for i, o := range base {
		options[i] = TaskRecapScopeOption{ScopeOption: o, Count: counts[o.Key]}
	}
	active := ""
	if len(base) > 0 {
		active = base[0].Key
	}
	return &TaskRecapScope{Field: scope.Field, Active: active, Options: options}
}

// scopeOptions lists the scope catalog in catalog order with labels and palettes.
func scopeOptions(scope *ScopeSpec, catalogs map[string]any) ([]ScopeOption, error) {
	keys, labels, err := resolveEnumCatalog(scope.From, catalogs)
	if err != nil {
		return nil, err
	}
	palettes := catalogRowPalettes(scope.From, catalogs)
	options := make([]ScopeOption, len(keys))
	for i, key := range keys {
		options[i] = ScopeOption{Key: key, Label: labels[i], Palette: palettes[key]}
	}
	return options, nil
}

// FilteredByScope selects the active scope key and drops rows of other keys.
// Requested nil, empty or unknown clamps to the first catalog key.
// No-op without a scope.
func (t TaskRecapTable) FilteredByScope(requested *string) TaskRecapTable {
	if t.Scope == nil || len(t.Scope.Options) == 0 {
		return t
	}
	scope := *t.Scope
	if requested != nil {
		for _, o := range scope.Options {
			if o.Key == *requested {
				scope.Active = o.Key
				break
			}
		}
	}
	filtered := make([]TaskRecapRow, 0, len(t.Rows))
	for _, row := range t.Rows {
		if row.scopeRaw == scope.Active {
			filtered = append(filtered, row)
		}
	}
	t.Rows = filtered
	t.Scope = &scope
	return t
}

// catalogRowPalettes maps catalog keys → palette names for a labelsFrom-style spec.
// Only base catalog rows with palette.Valid colors; append rows are ignored.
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

func entityScopeRaw(field string, facts map[string]any) string {
	v, has := facts[field]
	if !has || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func projectSubmissionRecap(leaf TaskConfig, matched []Submission) TaskRecapTable {
	payload := taskPayload(leaf)
	var schema map[string]any
	if payload != nil {
		schema, _ = payload["schema"].(map[string]any)
	}
	titles := schemaPropertyTitles(schema)

	keyOrder := make([]string, 0)
	seen := map[string]struct{}{}
	for _, sub := range matched {
		keys := make([]string, 0, len(sub.Facts))
		for k := range sub.Facts {
			if k == "" {
				continue
			}
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if _, ok := seen[k]; ok {
				continue
			}
			seen[k] = struct{}{}
			keyOrder = append(keyOrder, k)
		}
	}

	cols := make([]TaskRecapCol, 0, len(keyOrder))
	for _, k := range keyOrder {
		title := k
		if titles != nil {
			if t, ok := titles[k]; ok && t != "" {
				title = t
			}
		}
		cols = append(cols, TaskRecapCol{Key: k, Title: title})
	}

	rows := make([]TaskRecapRow, 0, len(matched))
	for i := len(matched) - 1; i >= 0; i-- {
		sub := matched[i]
		rows = append(rows, TaskRecapRow{
			Key:          sub.Timestamp,
			Cells:        cloneFacts(sub.Facts),
			SubmissionID: sub.Timestamp,
			Timestamp:    sub.Timestamp,
			UserID:       sub.UserID,
			UserName:     submissionUserName(sub),
		})
	}

	return TaskRecapTable{Mode: taskRecapModeSubmission, Columns: cols, Rows: rows}
}

func submissionUserName(sub Submission) string {
	name := strings.TrimSpace(sub.UserName)
	if name == "" {
		return strings.TrimSpace(sub.UserID)
	}
	return name
}

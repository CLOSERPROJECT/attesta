package org

import (
	"fmt"
	"sort"
	"strings"
)

const (
	taskRecapModeEntity     = "entity"
	taskRecapModeSubmission = "submission"
)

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
	// scopeKey is the Scope fact raw, so the Scope can count and filter before paging.
	scopeKey string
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
		scope, err := parseTaskScope(leaf)
		if err != nil {
			return TaskRecapTable{}, fmt.Errorf("org: task %q: %w", addr.TaskID, err)
		}
		return projectEntityRecap(*spec, scope, domain, matched, cfg.Catalogs), nil
	}
	return projectSubmissionRecap(leaf, matched), nil
}

func projectEntityRecap(spec RecapSpec, scope *TaskScope, domain Domain, matched []Submission, catalogs map[string]any) TaskRecapTable {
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
		scopeKey := ""
		if scope != nil {
			scopeKey = scope.keyOf(facts)
		}
		rows = append(rows, TaskRecapRow{
			Key:          id,
			Cells:        cells,
			SubmissionID: a.latest.Timestamp,
			Timestamp:    a.latest.Timestamp,
			UserID:       a.latest.UserID,
			UserName:     submissionUserName(a.latest),
			scopeKey:     scopeKey,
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

func projectRecapScope(scope *TaskScope, rows []TaskRecapRow, catalogs map[string]any) *TaskRecapScope {
	if scope == nil {
		return nil
	}
	narrowed, _ := scope.narrow(rows, catalogs, "")
	return narrowed
}

// FilteredByScope selects the active scope key and drops rows of other keys.
// Requested nil, empty or unknown clamps to the first catalog key.
// No-op without a scope.
func (t TaskRecapTable) FilteredByScope(requested *string) TaskRecapTable {
	if t.Scope == nil {
		return t
	}
	want := ""
	if requested != nil {
		want = *requested
	}
	t.Scope, t.Rows = t.Scope.activate(t.Rows, want)
	return t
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

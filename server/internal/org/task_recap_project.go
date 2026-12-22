package org

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

const (
	taskRecapModeEntity     = "entity"
	taskRecapModeSubmission = "submission"
)

// Clients read TaskRecapTable.Limit; nothing else may hold the page size.
const TaskRecapPageSize = 7

// Total counts the active Scope's rows; Offset is clamped and indexes Rows[0] within them.
type TaskRecapTable struct {
	Mode    string          `json:"mode"` // "entity" | "submission"
	Scope   *TaskRecapScope `json:"scope,omitempty"`
	Columns []TaskRecapCol  `json:"columns"`
	Rows    []TaskRecapRow  `json:"rows"`
	Total   int             `json:"total"`
	Offset  int             `json:"offset"`
	Limit   int             `json:"limit"`
}

// TaskRecapPage asks for a window of the Recap. Offset past the end lands on
// the last page; an empty or unknown Scope means the first catalog key.
type TaskRecapPage struct {
	Offset int
	Scope  string
}

// pageRows aligns offset to a page start so hand-written offsets cannot yield
// overlapping pages, and clamps it so a shrunk table still paints its last page.
func pageRows(rows []TaskRecapRow, offset, size int) ([]TaskRecapRow, int) {
	total := len(rows)
	offset = max(offset, 0) / size * size
	if offset >= total && total > 0 {
		offset = (total - 1) / size * size
	}
	end := min(offset+size, total)
	if offset >= end {
		return []TaskRecapRow{}, 0
	}
	return rows[offset:end], offset
}

// TaskRecapCol is one table column.
type TaskRecapCol struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Format string `json:"format,omitempty"`
	// Titles holds the authored titles of the properties inside the column's objects, by path
	// from the column: "panelId", "site.plan". Rows of a list add nothing to a path. A property
	// without a title is left out. Submission mode only.
	Titles map[string]string `json:"titles,omitempty"`
	// Order lists those properties as the Task form shows them, titled or not, by the same
	// paths. Submission mode only.
	Order []string `json:"order,omitempty"`
}

// TaskRecapRow is one overview row (entity id or submission timestamp as Key).
type TaskRecapRow struct {
	Key          string         `json:"key"`
	Cells        map[string]any `json:"cells"`
	SubmissionID string         `json:"submissionId"` // Submission.Timestamp of the row's latest touch
	Timestamp    string         `json:"timestamp"`
	UserID       string         `json:"userId"`
	UserName     string         `json:"userName"`
	// Role is the one the person acted in, by slug; RoleName is what the Config calls it now.
	Role     string         `json:"role"`
	RoleName string         `json:"roleName"`
	Links    []HttpLinkItem `json:"links,omitempty"`
	// Raw, so the Scope can count and filter before paging.
	scopeKey string
}

// Scope counts, then the Scope filter, then paging. Caller attaches LinkStore
// links; no matching Submissions yield an empty table (LoadTaskRecap maps that
// to ErrNotFound).
func ProjectTaskRecap(cfg OrgConfig, domain Domain, addr SubmissionAddress, page TaskRecapPage) (TaskRecapTable, error) {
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
	scope, err := parseTaskScope(leaf)
	if err != nil {
		return TaskRecapTable{}, fmt.Errorf("org: task %q: %w", addr.TaskID, err)
	}
	var table TaskRecapTable
	// What the person sent is all there is to show when it made no row, as a rejected load
	// accepts no batch. The Scope counts entity rows, so it does not apply then.
	if spec != nil && !touchesKind(matched, spec.Entity) {
		spec, scope = nil, nil
	}
	if spec != nil {
		table = projectEntityRecap(*spec, scope, domain, matched, cfg.Catalogs)
	} else {
		table = projectSubmissionRecap(leaf, scope, matched)
	}
	if scope != nil {
		table.Scope, table.Rows = scope.narrow(table.Rows, cfg.Catalogs, page.Scope)
	}
	table.Limit = TaskRecapPageSize
	table.Total = len(table.Rows)
	table.Rows, table.Offset = pageRows(table.Rows, page.Offset, TaskRecapPageSize)
	for i := range table.Rows {
		table.Rows[i].RoleName = roleName(cfg, table.Rows[i].Role)
	}
	return table, nil
}

func touchesKind(subs []Submission, kind string) bool {
	return slices.ContainsFunc(subs, func(sub Submission) bool {
		return slices.ContainsFunc(sub.EntitiesTouched, func(touch EntityTouch) bool {
			return touch.Entity == kind && strings.TrimSpace(touch.ID) != ""
		})
	})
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
		rows = append(rows, TaskRecapRow{
			Key:          id,
			Cells:        cells,
			SubmissionID: a.latest.Timestamp,
			Timestamp:    a.latest.Timestamp,
			UserID:       a.latest.UserID,
			UserName:     submissionUserName(a.latest),
			Role:         a.latest.Role,
			scopeKey:     scope.keyOf(facts),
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
		Columns: cols,
		Rows:    rows,
	}
}

func projectSubmissionRecap(leaf TaskConfig, scope *TaskScope, matched []Submission) TaskRecapTable {
	payload := taskPayload(leaf)
	var schema map[string]any
	if payload != nil {
		schema, _ = payload["schema"].(map[string]any)
	}
	titles := schemaPropertyTitles(schema)
	props, _ := schema["properties"].(map[string]any)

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

	ui, _ := payload["uiSchema"].(map[string]any)
	sortByFieldOrder(keyOrder, ui)

	cols := make([]TaskRecapCol, 0, len(keyOrder))
	for _, k := range keyOrder {
		title := k
		if titles != nil {
			if t, ok := titles[k]; ok && t != "" {
				title = t
			}
		}
		prop, _ := props[k].(map[string]any)
		propUi, _ := ui[k].(map[string]any)
		cols = append(cols, TaskRecapCol{
			Key:    k,
			Title:  title,
			Titles: nestedPropertyTitles(prop),
			Order:  nestedFieldOrder(prop, propUi),
		})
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
			Role:         sub.Role,
			scopeKey:     scope.keyOf(sub.Facts),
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

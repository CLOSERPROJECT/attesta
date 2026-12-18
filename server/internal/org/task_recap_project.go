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

// TaskRecapGroup is one present groupBy value for tab navigation (catalog ∪ extras).
// Count is the full group size before page filter (same semantics as table Total).
// Palette is a role-palette name when the groupBy key is a catalog row with a valid color.
type TaskRecapGroup struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Count   int    `json:"count"`
	Palette string `json:"palette,omitempty"`
}

// TaskRecapTable is the server-projected overview table for one Submission address.
// Rows are newest-first and may be one page of the full table: Total counts
// every row and Offset is the index of Rows[0] within it.
type TaskRecapTable struct {
	Mode    string           `json:"mode"` // "entity" | "submission"
	GroupBy string           `json:"groupBy,omitempty"`
	Groups  []TaskRecapGroup `json:"groups,omitempty"`
	// Group is the active groupBy raw key when Groups is non-empty (may be "").
	Group   *string          `json:"group,omitempty"`
	Columns []TaskRecapCol   `json:"columns"`
	Rows    []TaskRecapRow   `json:"rows"`
	Total   int              `json:"total"`
	Offset  int              `json:"offset"`
}

// TaskRecapPage selects a window of TaskRecapTable rows. Limit 0 = every row.
// Group is the requested groupBy raw key; nil means default to the first present group.
type TaskRecapPage struct {
	Limit  int
	Offset int
	Group  *string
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
	// groupRaw is the unmapped groupBy fact (package-private; filter before page).
	groupRaw string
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
		s := *spec
		// once: groupBy is rejected at validate; strip here so a leaked spec keeps touch-order.
		if !taskSubmitMany(leaf) {
			s.GroupBy = ""
		}
		return projectEntityRecap(s, domain, matched, cfg.Catalogs), nil
	}
	return projectSubmissionRecap(leaf, matched), nil
}

func projectEntityRecap(spec RecapSpec, domain Domain, matched []Submission, catalogs map[string]any) TaskRecapTable {
	cols := make([]TaskRecapCol, 0, len(spec.Columns))
	labelMaps := make(map[string]map[string]string)
	var groupCatalogOrder []string
	var groupPalettes map[string]string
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
		if c.Field == spec.GroupBy {
			groupCatalogOrder = keys
			groupPalettes = catalogRowPalettes(c.LabelsFrom, catalogs)
		}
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

	type projectedRow struct {
		row      TaskRecapRow
		groupRaw string
	}

	kind := domain.Kind(spec.Entity)
	projected := make([]projectedRow, 0, len(order))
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
		groupRaw := entityRecapGroupRaw(spec.GroupBy, id, facts)
		projected = append(projected, projectedRow{
			row: TaskRecapRow{
				Key:          id,
				Cells:        cells,
				SubmissionID: a.latest.Timestamp,
				Timestamp:    a.latest.Timestamp,
				UserID:       a.latest.UserID,
				UserName:     submissionUserName(a.latest),
			},
			groupRaw: groupRaw,
		})
	}

	sort.SliceStable(projected, func(i, j int) bool {
		if projected[i].row.Timestamp != projected[j].row.Timestamp {
			return projected[i].row.Timestamp > projected[j].row.Timestamp
		}
		return projected[i].row.Key < projected[j].row.Key
	})

	if spec.GroupBy != "" {
		rank := make(map[string]int, len(groupCatalogOrder))
		for i, key := range groupCatalogOrder {
			rank[key] = i
		}
		afterCatalog := len(groupCatalogOrder)
		sort.SliceStable(projected, func(i, j int) bool {
			bi, ti := groupSortBucket(projected[i].groupRaw, rank, afterCatalog)
			bj, tj := groupSortBucket(projected[j].groupRaw, rank, afterCatalog)
			if bi != bj {
				return bi < bj
			}
			if ti != tj {
				return ti < tj
			}
			if projected[i].row.Timestamp != projected[j].row.Timestamp {
				return projected[i].row.Timestamp < projected[j].row.Timestamp
			}
			return projected[i].row.Key < projected[j].row.Key
		})
	}

	rows := make([]TaskRecapRow, len(projected))
	for i, p := range projected {
		row := p.row
		row.groupRaw = p.groupRaw
		rows[i] = row
	}

	var groups []TaskRecapGroup
	if spec.GroupBy != "" {
		raws := make([]string, len(projected))
		for i, p := range projected {
			raws[i] = p.groupRaw
		}
		groups = entityRecapGroups(groupCatalogOrder, labelMaps[spec.GroupBy], groupPalettes, raws)
	}

	return TaskRecapTable{
		Mode:    taskRecapModeEntity,
		GroupBy: spec.GroupBy,
		Groups:  groups,
		Columns: cols,
		Rows:    rows,
	}
}

// FilteredByGroup keeps Groups, selects the active group, and drops other rows.
// Requested nil → first present group. Unknown keys clamp to the first present.
// No-op when Groups is empty (no groupBy or no rows).
func (t TaskRecapTable) FilteredByGroup(requested *string) TaskRecapTable {
	if len(t.Groups) == 0 {
		return t
	}
	active := t.Groups[0].Key
	if requested != nil {
		want := *requested
		for _, g := range t.Groups {
			if g.Key == want {
				active = want
				break
			}
		}
	}
	filtered := make([]TaskRecapRow, 0, len(t.Rows))
	for _, row := range t.Rows {
		if row.groupRaw == active {
			filtered = append(filtered, row)
		}
	}
	t.Rows = filtered
	t.Group = &active
	return t
}

func entityRecapGroups(catalogOrder []string, labels map[string]string, palettes map[string]string, raws []string) []TaskRecapGroup {
	counts := make(map[string]int, len(raws))
	for _, raw := range raws {
		counts[raw]++
	}
	out := make([]TaskRecapGroup, 0, len(counts))
	seen := make(map[string]struct{}, len(counts))
	for _, key := range catalogOrder {
		n, ok := counts[key]
		if !ok {
			continue
		}
		out = append(out, taskRecapGroup(key, labels, palettes, n))
		seen[key] = struct{}{}
	}
	extras := make([]string, 0)
	for key := range counts {
		if _, ok := seen[key]; ok || key == "" {
			continue
		}
		extras = append(extras, key)
	}
	sort.Strings(extras)
	for _, key := range extras {
		// Extras are not catalog keys — no palette even if a stale map entry exists.
		out = append(out, TaskRecapGroup{Key: key, Label: entityRecapGroupLabel(key, labels), Count: counts[key]})
	}
	if n, ok := counts[""]; ok {
		out = append(out, TaskRecapGroup{Key: "", Label: entityRecapGroupLabel("", labels), Count: n})
	}
	return out
}

func taskRecapGroup(key string, labels, palettes map[string]string, count int) TaskRecapGroup {
	g := TaskRecapGroup{Key: key, Label: entityRecapGroupLabel(key, labels), Count: count}
	if key != "" && palettes != nil {
		if pal := palettes[key]; pal != "" {
			g.Palette = pal
		}
	}
	return g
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

func entityRecapGroupLabel(key string, labels map[string]string) string {
	if key == "" {
		return "—"
	}
	if labels != nil {
		if label, ok := labels[key]; ok && label != "" {
			return label
		}
	}
	return key
}

func entityRecapGroupRaw(groupBy, entityID string, facts map[string]any) string {
	if groupBy == "" {
		return ""
	}
	if groupBy == taskRecapFieldID {
		return entityID
	}
	v, has := facts[groupBy]
	if !has || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// groupSortBucket returns (bucket, tie). Catalog keys use catalog index; unknown
// non-empty keys share afterCatalog and tie lexicographically; empty trails.
func groupSortBucket(raw string, rank map[string]int, afterCatalog int) (bucket int, tie string) {
	if raw == "" {
		return afterCatalog + 1, ""
	}
	if i, ok := rank[raw]; ok {
		return i, ""
	}
	return afterCatalog, raw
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

package org

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// History views and paging (ADR-0022).
const (
	HistoryViewRows   = "rows"
	HistoryViewTotals = "totals"

	// HistoryRowsPageSize is how many rows one "load more" adds; HistoryRowsCap bounds
	// what a URL can ask for.
	HistoryRowsPageSize = 20
	HistoryRowsCap      = 200
)

// HistoryQuery selects a view. Range, From and To only matter to totals; Rows is how
// many rows the rows view shows.
type HistoryQuery struct {
	View  string
	Range string
	From  string
	To    string
	Rows  int
}

// History is the closed-entity board: the rows view (newest first) or the totals view.
type History struct {
	// Query is the query as resolved: defaults filled, bad input replaced.
	Query HistoryQuery
	Rows  []HistoryRow
	// More is true when closed roots remain after Rows.
	More   bool
	Totals []MeasureValue
	// Count is the closed roots the totals sum.
	Count int
}

// HistoryRow is one closed root entity with its measures. DigitalLink is the root's
// Passport link, empty when it has none; StreamInstanceID names the Org stream instance
// that owns the root, empty when the kind cannot tell.
type HistoryRow struct {
	EntityID         string
	Day              string
	DigitalLink      string
	StreamInstanceID string
	Measures         []MeasureValue
}

// PresentHistory is the History tab's entry: resolve the query, read the closed roots
// of the view and only the records its measures join to, and project. It never reads
// the Open Domain. A nil entity reader returns the resolved query with no rows.
//
// Only the rows view reads Passports, for DigitalLink; a nil passports reader or a
// root without a Passport leaves it empty. When a Passport read fails, the error is
// returned together with the rows projected without links.
func PresentHistory(ctx context.Context, entities DomainEntityReader, passports PassportReader, cfg OrgConfig, scope Scope, q HistoryQuery, now time.Time) (History, error) {
	q = resolveHistoryQuery(cfg, q, now)
	out := History{Query: q}
	if cfg.Stream == nil || cfg.Stream.History == nil || entities == nil {
		return out, nil
	}
	h := cfg.Stream.History
	ms, err := compileMeasures(cfg)
	if err != nil {
		return out, err
	}
	closedWhen, err := compileExpr(h.ClosedWhen, nil)
	if err != nil {
		return out, fmt.Errorf("org: stream.history.closedWhen: %w", err)
	}
	show := historyShowKeys(h)
	plan := ms.need(show...)

	var ids []string
	var domain Domain
	switch q.View {
	case HistoryViewRows:
		domain, ids, out.More, err = readHistoryRoots(ctx, entities, scope, h.Entity, closedWhen, q.Rows)
	case HistoryViewTotals:
		domain, ids, err = readHistoryWindow(ctx, entities, cfg, scope, h.Entity, closedWhen, q.From, q.To)
	default:
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err := readMeasureJoins(ctx, entities, cfg, scope, plan, ids, &domain); err != nil {
		return out, err
	}
	ev := newExprDomain(domain, cfg.Catalogs, "")
	if q.View == HistoryViewTotals {
		out.Totals, out.Count = projectHistoryTotals(plan, ev, ids, show)
		return out, nil
	}
	out.Rows = projectHistoryRows(cfg, plan, ev, ids, show)
	links, err := readHistoryDigitalLinks(ctx, passports, scope, out.Rows)
	if err != nil {
		return out, err
	}
	for i := range out.Rows {
		out.Rows[i].DigitalLink = links[out.Rows[i].EntityID]
	}
	return out, nil
}

func readHistoryDigitalLinks(ctx context.Context, passports PassportReader, scope Scope, rows []HistoryRow) (map[string]string, error) {
	if passports == nil {
		return nil, nil
	}
	links := make(map[string]string, len(rows))
	for _, row := range rows {
		rec, err := passports.Get(ctx, scope, row.EntityID)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if rec.DigitalLink != "" {
			links[row.EntityID] = rec.DigitalLink
		}
	}
	return links, nil
}

// resolveHistoryQuery fills the view, range and row count when blank, unconfigured or
// out of bounds. A custom range with unusable dates keeps its range, prefilled with the
// last seven days, so the picker can reach custom before the dates are typed. When the
// plant day is unbound the range stays empty (ADR-0021).
func resolveHistoryQuery(cfg OrgConfig, q HistoryQuery, now time.Time) HistoryQuery {
	out := HistoryQuery{
		View: resolveHistoryView(cfg, q.View), Range: q.Range,
		From: strings.TrimSpace(q.From), To: strings.TrimSpace(q.To), Rows: q.Rows,
	}
	if out.Rows <= 0 {
		out.Rows = HistoryRowsPageSize
	}
	out.Rows = min(out.Rows, HistoryRowsCap)
	if !containsString(HistoryRanges, out.Range) {
		out.Range = HistoryRange7Days
	}
	start, end, ok := historyRange(cfg, out.Range, out.From, out.To, now)
	out.From, out.To = start, end
	if !ok {
		out.From, out.To = "", ""
	}
	return out
}

// resolveHistoryView is view when configured, else totals when configured: the period summary is what History opens on.
func resolveHistoryView(cfg OrgConfig, view string) string {
	if cfg.Stream == nil || !historyHasViews(cfg.Stream.History) {
		return ""
	}
	views := cfg.Stream.History.Views
	switch {
	case view == HistoryViewRows && views.Rows != nil, view == HistoryViewTotals && views.Totals != nil:
		return view
	case views.Totals != nil:
		return HistoryViewTotals
	}
	return HistoryViewRows
}

// historyShowKeys is history.show with blanks trimmed, the keys the History view reads.
func historyShowKeys(h *StreamHistory) []string {
	keys := make([]string, 0, len(h.Show))
	for _, raw := range h.Show {
		keys = append(keys, strings.TrimSpace(raw))
	}
	return keys
}

// readHistoryRoots pages the kind newest first, keeping the roots closedWhen accepts,
// until it holds limit+1 of them or the kind runs out. The extra root only says that
// more remain: ids and the Domain hold the first limit. A store with no Domain yet
// has no history.
func readHistoryRoots(ctx context.Context, store DomainEntityReader, scope Scope, kind string, closedWhen *compiledExpr, limit int) (domain Domain, ids []string, more bool, err error) {
	domain = EmptyDomain()
	entities, meta := EntityMap{}, map[string]EntityMeta{}
	pageSize := max(limit+1, 50)
	cursor := EntityCursor{}
	for len(ids) <= limit {
		page, pageMeta, err := store.ListEntitiesNewest(ctx, scope, kind, cursor, pageSize)
		if errors.Is(err, ErrNotFound) {
			break
		}
		if err != nil {
			return EmptyDomain(), nil, false, err
		}
		order := newestFirst(page, pageMeta)
		for _, id := range order {
			if len(ids) > limit {
				break
			}
			if historyClosed(closedWhen, page[id]) {
				ids = append(ids, id)
				entities[id], meta[id] = page[id], pageMeta[id]
			}
		}
		if len(order) < pageSize {
			break
		}
		last := order[len(order)-1]
		cursor = EntityCursor{CreatedAt: pageMeta[last].CreatedAt, ID: last}
	}
	if more = len(ids) > limit; more {
		delete(entities, ids[limit])
		delete(meta, ids[limit])
		ids = ids[:limit]
	}
	domain.Entities[kind] = entities
	domain.EntityMeta = map[string]map[string]EntityMeta{kind: meta}
	return domain, ids, more, nil
}

// readHistoryWindow reads the closed roots created inside the plant-day window, newest
// first. An unbound plant day has no window and no history.
func readHistoryWindow(ctx context.Context, store DomainEntityReader, cfg OrgConfig, scope Scope, kind string, closedWhen *compiledExpr, from, to string) (Domain, []string, error) {
	domain := EmptyDomain()
	if from == "" || to == "" {
		return domain, nil, nil
	}
	start, end, err := plantDayTimeRange(cfg, from, to)
	if err != nil {
		return EmptyDomain(), nil, err
	}
	page, pageMeta, err := store.ListEntitiesByCreatedAt(ctx, scope, kind, start, end)
	if errors.Is(err, ErrNotFound) {
		return domain, nil, nil
	}
	if err != nil {
		return EmptyDomain(), nil, err
	}
	entities, meta := EntityMap{}, map[string]EntityMeta{}
	var ids []string
	for _, id := range newestFirst(page, pageMeta) {
		if historyClosed(closedWhen, page[id]) {
			ids = append(ids, id)
			entities[id], meta[id] = page[id], pageMeta[id]
		}
	}
	domain.Entities[kind] = entities
	domain.EntityMeta = map[string]map[string]EntityMeta{kind: meta}
	return domain, ids, nil
}

// historyClosed is closedWhen over one root's facts; a failing expression is not closed.
func historyClosed(closedWhen *compiledExpr, facts map[string]any) bool {
	value, err := closedWhen.eval(facts)
	return err == nil && truthy(value)
}

// newestFirst orders ids by creation stamp, then id, both descending: the order the
// store pages in.
func newestFirst(entities EntityMap, meta map[string]EntityMeta) []string {
	ids := make([]string, 0, len(entities))
	for id := range entities {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := meta[ids[i]].CreatedAt, meta[ids[j]].CreatedAt
		if !a.Equal(b) {
			return a.After(b)
		}
		return ids[i] > ids[j]
	})
	return ids
}

// readMeasureJoins adds to domain the entities the plan joins to the roots: one exact
// ref read per join, so a page loads what its measures read and nothing else.
func readMeasureJoins(ctx context.Context, store DomainEntityReader, cfg OrgConfig, scope Scope, plan *measureSet, ids []string, domain *Domain) error {
	if len(ids) == 0 {
		return nil
	}
	root := cfg.Stream.History.Entity
	for _, j := range plan.joins() {
		entities, meta, err := LoadReferencing(ctx, store, cfg.Domain, scope, j.kind, root, j.via, ids)
		if err != nil {
			return err
		}
		if domain.Entities[j.kind] == nil {
			domain.Entities[j.kind] = EntityMap{}
		}
		if domain.EntityMeta[j.kind] == nil {
			domain.EntityMeta[j.kind] = map[string]EntityMeta{}
		}
		for id, facts := range entities {
			domain.Entities[j.kind][id] = facts
			domain.EntityMeta[j.kind][id] = meta[id]
		}
	}
	return nil
}

func projectHistoryRows(cfg OrgConfig, plan *measureSet, ev *exprDomain, ids, show []string) []HistoryRow {
	kind := cfg.Stream.History.Entity
	rows := make([]HistoryRow, 0, len(ids))
	for _, id := range ids {
		rows = append(rows, HistoryRow{
			EntityID:         id,
			Day:              plantDay(cfg, ev.EntityMeta[kind][id].CreatedAt),
			StreamInstanceID: historyStreamInstanceID(cfg, id, ev.Entities[kind][id]),
			Measures:         plan.values(plan.row(ev, id), show),
		})
	}
	return rows
}

// projectHistoryTotals sums the roots' rows, so a ratio is computed over the sums.
func projectHistoryTotals(plan *measureSet, ev *exprDomain, ids, show []string) ([]MeasureValue, int) {
	rows := make([]measureRow, 0, len(ids))
	for _, id := range ids {
		rows = append(rows, plan.row(ev, id))
	}
	return plan.values(plan.sum(rows), show), len(ids)
}

func historyStreamInstanceID(cfg OrgConfig, id string, facts map[string]any) string {
	anchor := strings.TrimSpace(cfg.Stream.Instance.Entity)
	root := strings.TrimSpace(cfg.Stream.History.Entity)
	if anchor == "" {
		return ""
	}
	if root == anchor {
		return id
	}
	field, err := cfg.Domain.JoinVia(root, anchor, "")
	if err != nil {
		return ""
	}
	return refID(facts, field)
}

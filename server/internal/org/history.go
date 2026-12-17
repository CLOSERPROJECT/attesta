package org

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// History is the closed-entity board for one plant-day window (ADR-0022 rows).
type History struct {
	Zoom string
	From string
	To   string
	// Drill is unused after ADR-0022 (no zoom tree); kept for present-board views.
	Drill string
	Cards []HistoryCard
}

// HistoryCard is one closed root entity row.
type HistoryCard struct {
	Key      string
	Title    string
	Day      string
	Measures []MeasureValue
	Ratios   []HistoryRatioValue
	DayBars  []HistoryDayBar
	// Entity-leaf link data. Page builds hrefs.
	EntityID         string
	DigitalLink      string
	StreamInstanceID string
}

// HistoryRatioValue is retained for present-board mapping; thin rows put ratios in Measures.
type HistoryRatioValue struct {
	Label string
	Value float64
}

// HistoryDayBar is retained for present-board mapping; unused without zoom.
type HistoryDayBar struct {
	Day      string
	Measures []MeasureValue
}

// HistoryQuery selects an inclusive plant-day window (Zoom ignored).
type HistoryQuery struct {
	Zoom string
	From string
	To   string
}

type historyEntity struct {
	id    string
	facts map[string]any
	day   string
	at    time.Time
}

// PresentHistory is the History present-board entry: resolve window, load Domain, project rows.
// Blank or unparseable/inverted From/To are replaced (seven inclusive plant days ending at now).
// A nil store returns the resolved query with no cards.
// Passport DigitalLinks are not loaded here — callers may EnrichHistoryDigitalLinks after.
func PresentHistory(ctx context.Context, store DomainStore, cfg OrgConfig, scope Scope, q HistoryQuery, now time.Time) (History, error) {
	q = resolveHistoryQuery(cfg, q, now)
	out := History{From: q.From, To: q.To}
	if cfg.Stream == nil || cfg.Stream.History == nil || store == nil {
		return out, nil
	}
	domain, err := ReadHistoryDomain(ctx, store, cfg, scope, q.From, q.To)
	if err != nil {
		return out, err
	}
	return ProjectHistory(cfg, domain, q)
}

// EnrichHistoryDigitalLinks fills DigitalLink on leaf History cards from DPPStore (optional adapter post-step).
// Nil dpps or no EntityIDs leaves hist unchanged. ErrNotFound on Get is skipped.
func EnrichHistoryDigitalLinks(ctx context.Context, hist History, dpps DPPStore, scope Scope) (History, error) {
	if dpps == nil || len(hist.Cards) == 0 {
		return hist, nil
	}
	seen := map[string]struct{}{}
	var ids []string
	for _, c := range hist.Cards {
		id := strings.TrimSpace(c.EntityID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return hist, nil
	}
	links := make(map[string]string, len(ids))
	for _, id := range ids {
		rec, err := dpps.Get(ctx, scope, id)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				continue
			}
			return hist, err
		}
		if rec.DigitalLink != "" {
			links[id] = rec.DigitalLink
		}
	}
	if len(links) == 0 {
		return hist, nil
	}
	out := hist
	out.Cards = append([]HistoryCard(nil), hist.Cards...)
	for i := range out.Cards {
		if link, ok := links[out.Cards[i].EntityID]; ok {
			out.Cards[i].DigitalLink = link
		}
	}
	return out, nil
}

// resolveHistoryQuery fills From/To when blank or not a valid inclusive plant-day window.
// When the plant day is unbound, blank/invalid From/To stay empty — no silent UTC window (ADR-0021).
// Zoom is ignored (no zoom tree).
func resolveHistoryQuery(cfg OrgConfig, q HistoryQuery, now time.Time) HistoryQuery {
	from := strings.TrimSpace(q.From)
	to := strings.TrimSpace(q.To)
	if !validPlantDay(from) || !validPlantDay(to) || from > to {
		if defFrom, defTo, ok := defaultHistoryPlantDays(cfg, now); ok {
			from, to = defFrom, defTo
		} else {
			from, to = "", ""
		}
	}
	return HistoryQuery{From: from, To: to}
}

// ReadHistoryDomain loads focus entities in the plant-day window plus kinds needed
// for history.Show measures (sum/count kinds ≠ root, ratio operands expanded).
func ReadHistoryDomain(ctx context.Context, store DomainStore, cfg OrgConfig, scope Scope, from, to string) (Domain, error) {
	if cfg.Stream == nil || cfg.Stream.History == nil {
		return EmptyDomain(), nil
	}
	start, end, err := plantDayTimeRange(cfg, from, to)
	if err != nil {
		return EmptyDomain(), err
	}
	h := cfg.Stream.History
	entities, meta, err := store.ListEntitiesByCreatedAt(ctx, scope, h.Entity, start, end)
	if err != nil {
		return EmptyDomain(), err
	}
	out := EmptyDomain()
	out.Entities[h.Entity] = entities
	out.EntityMeta = map[string]map[string]EntityMeta{h.Entity: meta}
	focusIDs := make([]string, 0, len(entities))
	for id := range entities {
		focusIDs = append(focusIDs, id)
	}
	ms, err := compileMeasures(cfg)
	if err != nil {
		return EmptyDomain(), err
	}
	for _, j := range ms.need(historyShowKeys(h)...).joins() {
		rel, relMeta, err := LoadReferencing(ctx, store, cfg.Domain, scope, j.kind, h.Entity, j.via, focusIDs)
		if err != nil {
			return EmptyDomain(), err
		}
		if out.Entities[j.kind] == nil {
			out.Entities[j.kind] = EntityMap{}
			out.EntityMeta[j.kind] = map[string]EntityMeta{}
		}
		for id, facts := range rel {
			out.Entities[j.kind][id] = facts
			out.EntityMeta[j.kind][id] = relMeta[id]
		}
	}
	return out, nil
}

// historyShowKeys is history.show with blanks trimmed, the keys the History rows read.
func historyShowKeys(h *StreamHistory) []string {
	keys := make([]string, 0, len(h.Show))
	for _, raw := range h.Show {
		keys = append(keys, strings.TrimSpace(raw))
	}
	return keys
}

// ProjectHistory builds one row card per closed root over a Domain already loaded for the window.
// Leaf cards get EntityID / StreamInstanceID; DigitalLink stays empty until EnrichHistoryDigitalLinks.
// Zoom/query Zoom are ignored.
func ProjectHistory(cfg OrgConfig, domain Domain, q HistoryQuery) (History, error) {
	if cfg.Stream == nil || cfg.Stream.History == nil {
		return History{}, nil
	}
	from := strings.TrimSpace(q.From)
	to := strings.TrimSpace(q.To)
	if from == "" || to == "" {
		return History{}, fmt.Errorf("org: history from and to plant days are required")
	}
	if _, _, err := plantDayTimeRange(cfg, from, to); err != nil {
		return History{}, err
	}
	closed, err := historyClosedEntities(cfg, domain)
	if err != nil {
		return History{}, err
	}
	// Newest first by CreatedAt; id ascending for equal stamps.
	sort.SliceStable(closed, func(i, j int) bool {
		if !closed[i].at.Equal(closed[j].at) {
			return closed[i].at.After(closed[j].at)
		}
		return closed[i].id < closed[j].id
	})

	ms, err := compileMeasures(cfg)
	if err != nil {
		return History{}, err
	}
	plan := ms.need(historyShowKeys(cfg.Stream.History)...)
	ev := newExprDomain(domain, cfg.Catalogs, "")
	out := History{
		From:  from,
		To:    to,
		Cards: make([]HistoryCard, 0, len(closed)),
	}
	for _, ent := range closed {
		out.Cards = append(out.Cards, projectHistoryRow(cfg, plan, ev, ent))
	}
	return out, nil
}

func projectHistoryRow(cfg OrgConfig, plan *measureSet, ev *exprDomain, ent historyEntity) HistoryCard {
	return HistoryCard{
		Key:              ent.id,
		Title:            ent.id,
		Day:              ent.day,
		Measures:         plan.values(plan.row(ev, ent.id), historyShowKeys(cfg.Stream.History)),
		EntityID:         ent.id,
		StreamInstanceID: historyStreamInstanceID(cfg, ent),
	}
}

func historyStreamInstanceID(cfg OrgConfig, ent historyEntity) string {
	anchor := strings.TrimSpace(cfg.Stream.Instance.Entity)
	root := strings.TrimSpace(cfg.Stream.History.Entity)
	if anchor == "" {
		return ""
	}
	if root == anchor {
		return ent.id
	}
	field, err := cfg.Domain.JoinVia(root, anchor, "")
	if err != nil {
		return ""
	}
	return refID(ent.facts, field)
}

func historyClosedEntities(cfg OrgConfig, domain Domain) ([]historyEntity, error) {
	hist := cfg.Stream.History
	kind := hist.Entity
	expr := hist.ClosedWhen
	var out []historyEntity
	for id, facts := range domain.Entities[kind] {
		value, err := evaluateExpr(expr, facts, nil)
		if err != nil {
			return nil, fmt.Errorf("org: history closedWhen of %s/%s: %w", kind, id, err)
		}
		if !truthy(value) {
			continue
		}
		meta := domain.EntityMeta[kind][id]
		out = append(out, historyEntity{
			id:    id,
			facts: facts,
			day:   plantDay(cfg, meta.CreatedAt),
			at:    meta.CreatedAt,
		})
	}
	return out, nil
}

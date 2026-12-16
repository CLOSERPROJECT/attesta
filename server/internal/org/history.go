package org

import (
	"context"
	"errors"
	"fmt"
	"reflect"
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
	Measures []HistoryMeasureValue
	Ratios   []HistoryRatioValue
	DayBars  []HistoryDayBar
	// Entity-leaf link data. Page builds hrefs.
	EntityID         string
	DigitalLink      string
	StreamInstanceID string
}

// HistoryMeasureBy is one catalog-ordered (or unknown trailing) bucket of a Show measure.
type HistoryMeasureBy struct {
	Key     string  `json:"key"`
	Label   string  `json:"label"`
	Palette string  `json:"palette"`
	Value   float64 `json:"value"`
}

// HistoryMeasureValue is a Show measure for one card (optional By breakdown).
type HistoryMeasureValue struct {
	Label string
	Unit  string
	Value float64
	By    []HistoryMeasureBy
}

// HistoryRatioValue is retained for present-board mapping; thin rows put ratios in Measures.
type HistoryRatioValue struct {
	Label string
	Value float64
}

// HistoryDayBar is retained for present-board mapping; unused without zoom.
type HistoryDayBar struct {
	Day      string
	Measures []HistoryMeasureValue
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

type historyLoadSpec struct {
	kind string
	via  string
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
	for _, spec := range historyShowLoadSpecs(cfg) {
		rel, relMeta, err := LoadReferencing(ctx, store, cfg.Domain, scope, spec.kind, h.Entity, spec.via, focusIDs)
		if err != nil {
			return EmptyDomain(), err
		}
		if out.Entities[spec.kind] == nil {
			out.Entities[spec.kind] = EntityMap{}
			out.EntityMeta[spec.kind] = map[string]EntityMeta{}
		}
		for id, facts := range rel {
			out.Entities[spec.kind][id] = facts
			out.EntityMeta[spec.kind][id] = relMeta[id]
		}
	}
	return out, nil
}

// historyShowLoadSpecs lists (kind, via) pairs to LoadReferencing for Show measures.
func historyShowLoadSpecs(cfg OrgConfig) []historyLoadSpec {
	if cfg.Stream == nil || cfg.Stream.History == nil || len(cfg.Stream.Measures) == 0 {
		return nil
	}
	root := strings.TrimSpace(cfg.Stream.History.Entity)
	seen := map[string]struct{}{}
	var out []historyLoadSpec
	add := func(kind, via string) {
		kind, via = strings.TrimSpace(kind), strings.TrimSpace(via)
		if kind == "" || kind == root {
			return
		}
		key := kind + "\x00" + via
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, historyLoadSpec{kind: kind, via: via})
	}
	var visit func(key string)
	visit = func(key string) {
		key = strings.TrimSpace(key)
		m, ok := cfg.Stream.Measures[key]
		if !ok {
			return
		}
		mode, err := streamMeasureMode(m)
		if err != nil {
			return
		}
		switch mode {
		case "sum":
			kind, _, err := parseMeasureSum(m.Sum)
			if err == nil {
				add(kind, m.Via)
			}
		case "count":
			kind, err := parseMeasureCount(m.Count)
			if err == nil {
				add(kind, m.Via)
			}
		case "ratio":
			a, b, err := splitSlashOperands(m.Ratio)
			if err != nil {
				return
			}
			if _, ok := cfg.Stream.Measures[a]; ok {
				visit(a)
			}
			if _, ok := cfg.Stream.Measures[b]; ok {
				visit(b)
			}
		}
	}
	for _, key := range cfg.Stream.History.Show {
		visit(key)
	}
	return out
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

	out := History{
		From:  from,
		To:    to,
		Cards: make([]HistoryCard, 0, len(closed)),
	}
	for _, ent := range closed {
		card, err := projectHistoryRow(cfg, domain, ent)
		if err != nil {
			return History{}, err
		}
		out.Cards = append(out.Cards, card)
	}
	return out, nil
}

func projectHistoryRow(cfg OrgConfig, domain Domain, ent historyEntity) (HistoryCard, error) {
	hist := cfg.Stream.History
	measures := make([]HistoryMeasureValue, 0, len(hist.Show))
	for _, raw := range hist.Show {
		key := strings.TrimSpace(raw)
		mv, err := evalStreamShowMeasure(cfg, domain, ent, key)
		if err != nil {
			return HistoryCard{}, err
		}
		measures = append(measures, mv)
	}
	card := HistoryCard{
		Key:      ent.id,
		Title:    ent.id,
		Day:      ent.day,
		Measures: measures,
		EntityID: ent.id,
	}
	card.StreamInstanceID = historyStreamInstanceID(cfg, ent)
	return card, nil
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

func evalStreamShowMeasure(cfg OrgConfig, domain Domain, ent historyEntity, key string) (HistoryMeasureValue, error) {
	m, ok := cfg.Stream.Measures[key]
	if !ok {
		return HistoryMeasureValue{}, fmt.Errorf("org: history show measure %q is not a stream.measures key", key)
	}
	mode, err := streamMeasureMode(m)
	if err != nil {
		return HistoryMeasureValue{}, fmt.Errorf("org: stream.measures.%s: %w", key, err)
	}
	out := HistoryMeasureValue{Label: m.Label, Unit: m.Unit}
	root := strings.TrimSpace(cfg.Stream.History.Entity)
	byField := strings.TrimSpace(m.By)
	switch mode {
	case "sum":
		kind, field, err := parseMeasureSum(m.Sum)
		if err != nil {
			return HistoryMeasureValue{}, fmt.Errorf("org: stream.measures.%s.sum: %w", key, err)
		}
		if kind == root {
			out.Value = historyFloat(ent.facts[field])
			if byField != "" {
				out.By = historyMeasureBreakdown(cfg, kind, byField, historyAccumulateBy(
					[]map[string]any{ent.facts}, byField, func(facts map[string]any) float64 {
						return historyFloat(facts[field])
					},
				))
			}
			return out, nil
		}
		joined, err := historyJoinedFacts(cfg, domain, kind, root, ent.id, m.Via, m.Where)
		if err != nil {
			return HistoryMeasureValue{}, err
		}
		for _, facts := range joined {
			out.Value += historyFloat(facts[field])
		}
		if byField != "" {
			out.By = historyMeasureBreakdown(cfg, kind, byField, historyAccumulateBy(
				joined, byField, func(facts map[string]any) float64 {
					return historyFloat(facts[field])
				},
			))
		}
	case "count":
		kind, err := parseMeasureCount(m.Count)
		if err != nil {
			return HistoryMeasureValue{}, fmt.Errorf("org: stream.measures.%s.count: %w", key, err)
		}
		if kind == root {
			out.Value = 1
			if byField != "" {
				out.By = historyMeasureBreakdown(cfg, kind, byField, historyAccumulateBy(
					[]map[string]any{ent.facts}, byField, func(facts map[string]any) float64 { return 1 },
				))
			}
			return out, nil
		}
		joined, err := historyJoinedFacts(cfg, domain, kind, root, ent.id, m.Via, m.Where)
		if err != nil {
			return HistoryMeasureValue{}, err
		}
		out.Value = float64(len(joined))
		if byField != "" {
			out.By = historyMeasureBreakdown(cfg, kind, byField, historyAccumulateBy(
				joined, byField, func(facts map[string]any) float64 { return 1 },
			))
		}
	case "ratio":
		a, b, err := splitSlashOperands(m.Ratio)
		if err != nil {
			return HistoryMeasureValue{}, fmt.Errorf("org: stream.measures.%s.ratio: %w", key, err)
		}
		av, err := historyMeasureOperand(cfg, domain, ent, a)
		if err != nil {
			return HistoryMeasureValue{}, err
		}
		bv, err := historyMeasureOperand(cfg, domain, ent, b)
		if err != nil {
			return HistoryMeasureValue{}, err
		}
		if bv != 0 {
			out.Value = av / bv
		}
	case "expr":
		refs := historyRefsBinding(cfg, domain, ent.id)
		val, err := evaluateExpr(m.Expr, ent.facts, ExprBindings{"id": ent.id, "refs": refs})
		if err != nil {
			return HistoryMeasureValue{}, fmt.Errorf("org: history measure %q of %s: %w", key, ent.id, err)
		}
		out.Value = historyFloatSum(val)
	}
	return out, nil
}

func historyMeasureOperand(cfg OrgConfig, domain Domain, ent historyEntity, operand string) (float64, error) {
	operand = strings.TrimSpace(operand)
	if _, ok := cfg.Stream.Measures[operand]; ok {
		mv, err := evalStreamShowMeasure(cfg, domain, ent, operand)
		if err != nil {
			return 0, err
		}
		return mv.Value, nil
	}
	return historyFloat(ent.facts[operand]), nil
}

func historyJoinedFacts(cfg OrgConfig, domain Domain, kind, root, rootID, via, where string) ([]map[string]any, error) {
	field, err := cfg.Domain.JoinVia(kind, root, via)
	if err != nil {
		return nil, fmt.Errorf("org: history join %s→%s: %w", kind, root, err)
	}
	var out []map[string]any
	for _, id := range sortedKeys(domain.Entities[kind]) {
		facts := domain.Entities[kind][id]
		if refID(facts, field) != rootID {
			continue
		}
		if strings.TrimSpace(where) != "" {
			ok, err := evaluateExpr(where, facts, nil)
			if err != nil {
				return nil, fmt.Errorf("org: history measure where of %s/%s: %w", kind, id, err)
			}
			if !truthy(ok) {
				continue
			}
		}
		out = append(out, facts)
	}
	return out, nil
}

// historyRefsBinding builds $refs.<kind> as arrays of fact maps that reference rootID.
func historyRefsBinding(cfg OrgConfig, domain Domain, rootID string) map[string]any {
	root := strings.TrimSpace(cfg.Stream.History.Entity)
	out := map[string]any{}
	for kind, spec := range cfg.Domain.Entities {
		fields := spec.refsTo(root)
		if len(fields) == 0 {
			continue
		}
		var items []any
		for _, id := range sortedKeys(domain.Entities[kind]) {
			facts := domain.Entities[kind][id]
			for _, field := range fields {
				if refID(facts, field) == rootID {
					items = append(items, facts)
					break
				}
			}
		}
		out[kind] = items
	}
	return out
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

func historyFactKey(v any) string {
	s, ok := v.(string)
	if !ok {
		if v == nil {
			return ""
		}
		s = fmt.Sprint(v)
	}
	return strings.TrimSpace(s)
}

func historyAccumulateBy(factsList []map[string]any, byField string, contrib func(map[string]any) float64) map[string]float64 {
	buckets := map[string]float64{}
	for _, facts := range factsList {
		k := historyFactKey(facts[byField])
		if k == "" {
			continue
		}
		buckets[k] += contrib(facts)
	}
	return buckets
}

// historyMeasureBreakdown orders non-zero buckets by CatalogBreakdown, then unknown keys alpha-sorted.
func historyMeasureBreakdown(cfg OrgConfig, measureKind, byField string, buckets map[string]float64) []HistoryMeasureBy {
	if len(buckets) == 0 {
		return nil
	}
	catalog := CatalogBreakdown(cfg, measureKind, byField)
	inCatalog := make(map[string]struct{}, len(catalog))
	var out []HistoryMeasureBy
	for _, row := range catalog {
		inCatalog[row.Key] = struct{}{}
		v := buckets[row.Key]
		if v == 0 {
			continue
		}
		out = append(out, HistoryMeasureBy{
			Key: row.Key, Label: row.Label, Palette: row.Palette, Value: v,
		})
	}
	var unknown []string
	for k, v := range buckets {
		if v == 0 {
			continue
		}
		if _, ok := inCatalog[k]; ok {
			continue
		}
		unknown = append(unknown, k)
	}
	sort.Strings(unknown)
	for _, k := range unknown {
		out = append(out, HistoryMeasureBy{Key: k, Label: k, Value: buckets[k]})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func historyFloat(v any) float64 {
	if f, ok := floatFromAny(v); ok {
		return f
	}
	return 0
}

func historyFloatSum(v any) float64 {
	if v == nil {
		return 0
	}
	if f, ok := floatFromAny(v); ok {
		return f
	}
	arr := historyArray(v)
	if len(arr) == 0 {
		return 0
	}
	var sum float64
	for _, item := range arr {
		sum += historyFloat(item)
	}
	return sum
}

func historyArray(v any) []any {
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case []any:
		return t
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out
	}
	// JSONata returns a bare object when a filter matches exactly one item.
	return []any{v}
}

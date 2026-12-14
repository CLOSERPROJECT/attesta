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

// History is the closed-entity board for one zoom and plant-day window.
type History struct {
	Zoom  string
	From  string
	To    string
	Cards []HistoryCard
}

// HistoryCard is one group at the requested zoom.
type HistoryCard struct {
	Key      string
	Title    string
	Day      string
	Measures []HistoryMeasureValue
	Ratios   []HistoryRatioValue
	DayBars  []HistoryDayBar
	// Entity-leaf link data (empty at coarser zooms). Page builds hrefs.
	EntityID         string
	DigitalLink      string
	StreamInstanceID string
}

// HistoryMeasureValue is a summed measure for one card (optional breakdown).
type HistoryMeasureValue struct {
	Label string
	Unit  string
	Value float64
	By    map[string]float64
}

// HistoryRatioValue is Of/Over after group sums; 0 when Over is 0.
type HistoryRatioValue struct {
	Label string
	Value float64
}

// HistoryDayBar is one plant-day strip under a range card.
type HistoryDayBar struct {
	Day      string
	Measures []HistoryMeasureValue
}

// HistoryQuery selects zoom and an inclusive plant-day window.
type HistoryQuery struct {
	Zoom string
	From string
	To   string
}

type historyEntity struct {
	id    string
	facts map[string]any
	day   string
}

// PresentHistory is the History present-board entry: resolve default zoom/window, load Domain, project cards.
// Blank or unsupported Zoom and unparseable/inverted From/To are replaced (default zoom; seven inclusive plant days ending at now).
// A nil store returns the resolved query with no cards.
func PresentHistory(ctx context.Context, store DomainStore, cfg OrgConfig, scope Scope, q HistoryQuery, now time.Time, dpps DPPStore) (History, error) {
	q = resolveHistoryQuery(cfg, q, now)
	out := History{Zoom: q.Zoom, From: q.From, To: q.To}
	if cfg.Stream == nil || cfg.Stream.History == nil || store == nil {
		return out, nil
	}
	domain, err := ReadHistoryDomain(ctx, store, cfg, scope, q.From, q.To)
	if err != nil {
		return out, err
	}
	links, err := loadHistoryDigitalLinks(ctx, dpps, scope, domain, cfg.Stream.History.Entity)
	if err != nil {
		return out, err
	}
	hist, err := ProjectHistory(cfg, domain, q, links)
	if err != nil {
		return out, err
	}
	return hist, nil
}

// loadHistoryDigitalLinks prefetches DigitalLink strings for focus-entity ids (nil dpps → nil map).
func loadHistoryDigitalLinks(ctx context.Context, dpps DPPStore, scope Scope, domain Domain, kind string) (map[string]string, error) {
	if dpps == nil {
		return nil, nil
	}
	ents := domain.Entities[kind]
	if len(ents) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(ents))
	for id := range ents {
		rec, err := dpps.Get(ctx, scope, id)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				continue
			}
			return nil, err
		}
		if rec.DigitalLink != "" {
			out[id] = rec.DigitalLink
		}
	}
	return out, nil
}

// resolveHistoryQuery fills Zoom/From/To when blank, unsupported, or not a valid inclusive plant-day window.
func resolveHistoryQuery(cfg OrgConfig, q HistoryQuery, now time.Time) HistoryQuery {
	defTo := PlantDay(cfg, now)
	if defTo == "" {
		defTo = now.UTC().Format(time.DateOnly)
	}
	defFrom := shiftPlantDay(defTo, -6)

	zoom := strings.TrimSpace(q.Zoom)
	from := strings.TrimSpace(q.From)
	to := strings.TrimSpace(q.To)

	if !historyZoomConfigured(cfg, zoom) {
		if cfg.Stream != nil {
			zoom = DefaultHistoryZoomKey(cfg.Stream.History)
		} else {
			zoom = ""
		}
	}
	if !validPlantDay(from) || !validPlantDay(to) || from > to {
		from, to = defFrom, defTo
	}
	return HistoryQuery{Zoom: zoom, From: from, To: to}
}

func historyZoomConfigured(cfg OrgConfig, zoom string) bool {
	zoom = strings.TrimSpace(zoom)
	if zoom == "" || cfg.Stream == nil || cfg.Stream.History == nil {
		return false
	}
	_, err := FindHistoryZoom(cfg.Stream.History, zoom)
	return err == nil
}

func validPlantDay(day string) bool {
	_, err := time.Parse(time.DateOnly, strings.TrimSpace(day))
	return err == nil
}

func shiftPlantDay(day string, deltaDays int) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, deltaDays).Format(time.DateOnly)
}

// ReadHistoryDomain loads focus entities in the plant-day window plus related
// entities that reference those focus ids (not whole-kind streams).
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
	for _, kind := range h.Related {
		rel, relMeta, err := store.ListEntitiesReferencing(ctx, scope, kind, focusIDs)
		if err != nil {
			return EmptyDomain(), err
		}
		out.Entities[kind] = rel
		out.EntityMeta[kind] = relMeta
	}
	return out, nil
}

// ProjectHistory aggregates History over a Domain already loaded for the window.
// digitalLinks maps entity id → DigitalLink (nil/missing → empty DigitalLink on leaf cards).
func ProjectHistory(cfg OrgConfig, domain Domain, q HistoryQuery, digitalLinks map[string]string) (History, error) {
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
	hist := cfg.Stream.History
	zoomCfg, err := FindHistoryZoom(hist, q.Zoom)
	if err != nil {
		return History{}, err
	}
	closed, err := historyClosedEntities(cfg, domain)
	if err != nil {
		return History{}, err
	}
	ev := newExprDomain(domain, cfg.Catalogs, "")
	_ = ev.bindings("", nil)

	type bucket struct {
		key      string
		entities []historyEntity
		days     map[string]struct{}
	}
	buckets := map[string]*bucket{}
	order := []string{}
	for _, ent := range closed {
		key, err := historyGroupKey(zoomCfg, ent, ev)
		if err != nil {
			return History{}, err
		}
		b := buckets[key]
		if b == nil {
			b = &bucket{key: key, days: map[string]struct{}{}}
			buckets[key] = b
			order = append(order, key)
		}
		b.entities = append(b.entities, ent)
		if ent.day != "" {
			b.days[ent.day] = struct{}{}
		}
	}
	sort.Strings(order)

	out := History{Zoom: zoomCfg.Key, From: from, To: to, Cards: make([]HistoryCard, 0, len(order))}
	for _, key := range order {
		b := buckets[key]
		card, err := projectHistoryCard(hist, zoomCfg, b.key, b.entities, b.days, ev, digitalLinks)
		if err != nil {
			return History{}, err
		}
		out.Cards = append(out.Cards, card)
	}
	return out, nil
}

func projectHistoryCard(
	hist *StreamHistory,
	zoom HistoryZoom,
	key string,
	entities []historyEntity,
	days map[string]struct{},
	ev *exprDomain,
	digitalLinks map[string]string,
) (HistoryCard, error) {
	mode := HistoryZoomGroupMode(zoom)
	cardDay := ""
	if mode == HistoryZoomByDay {
		cardDay = key
	} else if len(days) == 1 {
		for d := range days {
			cardDay = d
		}
	}
	var measures []HistoryMeasureValue
	for _, ent := range entities {
		mv, err := evalHistoryMeasures(hist, ent, ev)
		if err != nil {
			return HistoryCard{}, err
		}
		sumHistoryMeasures(&measures, mv)
	}
	title, err := evalHistoryTitle(zoom, key, cardDay, entities, ev)
	if err != nil {
		return HistoryCard{}, err
	}
	card := HistoryCard{
		Key:      key,
		Title:    title,
		Day:      cardDay,
		Measures: measures,
		Ratios:   historyRatiosAfter(hist, measures),
	}
	if mode == HistoryZoomByRange {
		bars, err := historyDayBars(hist, entities, ev)
		if err != nil {
			return HistoryCard{}, err
		}
		card.DayBars = bars
	}
	if mode == HistoryZoomByEntity && len(entities) == 1 {
		if err := attachEntityLeafLinks(&card, hist, zoom, entities[0], ev, digitalLinks); err != nil {
			return HistoryCard{}, err
		}
	}
	return card, nil
}

// attachEntityLeafLinks sets EntityID, StreamInstanceID from the drill-parent's
// groupBy when present, and DigitalLink from a prefetched map when present.
func attachEntityLeafLinks(card *HistoryCard, hist *StreamHistory, zoom HistoryZoom, ent historyEntity, ev *exprDomain, digitalLinks map[string]string) error {
	card.EntityID = ent.id
	if parent, ok := historyZoomParent(hist, zoom.Key); ok && strings.TrimSpace(parent.GroupBy) != "" {
		b := historyBindings(ev, ent.id, ent.day)
		value, err := evaluateExpr(parent.GroupBy, ent.facts, b)
		if err != nil {
			return fmt.Errorf("org: history stream instance of %s: %w", ent.id, err)
		}
		card.StreamInstanceID = historyString(value)
	}
	card.DigitalLink = digitalLinks[ent.id]
	return nil
}

func historyDayBars(hist *StreamHistory, entities []historyEntity, ev *exprDomain) ([]HistoryDayBar, error) {
	byDay := map[string][]historyEntity{}
	for _, ent := range entities {
		if ent.day == "" {
			continue
		}
		byDay[ent.day] = append(byDay[ent.day], ent)
	}
	days := make([]string, 0, len(byDay))
	for d := range byDay {
		days = append(days, d)
	}
	sort.Strings(days)
	bars := make([]HistoryDayBar, 0, len(days))
	for _, d := range days {
		var measures []HistoryMeasureValue
		for _, ent := range byDay[d] {
			mv, err := evalHistoryMeasures(hist, ent, ev)
			if err != nil {
				return nil, err
			}
			sumHistoryMeasures(&measures, mv)
		}
		bars = append(bars, HistoryDayBar{Day: d, Measures: measures})
	}
	return bars, nil
}

func plantDayTimeRange(cfg OrgConfig, from, to string) (time.Time, time.Time, error) {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if from == "" || to == "" {
		return time.Time{}, time.Time{}, fmt.Errorf("org: history from and to plant days are required")
	}
	if cfg.Timezone == "" || cfg.Timezone == "Local" {
		return time.Time{}, time.Time{}, fmt.Errorf("org: history requires a plant timezone")
	}
	loc, err := loadPlantLocation(cfg.Timezone)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("org: history timezone: %w", err)
	}
	start, err := time.ParseInLocation(time.DateOnly, from, loc)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("org: history from %q: %w", from, err)
	}
	endDay, err := time.ParseInLocation(time.DateOnly, to, loc)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("org: history to %q: %w", to, err)
	}
	if endDay.Before(start) {
		return time.Time{}, time.Time{}, fmt.Errorf("org: history to %q is before from %q", to, from)
	}
	end := endDay.AddDate(0, 0, 1)
	return start.UTC(), end.UTC(), nil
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
		out = append(out, historyEntity{
			id:    id,
			facts: facts,
			day:   plantDay(cfg, domain.EntityMeta[kind][id].CreatedAt),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].id < out[j].id })
	return out, nil
}

func historyGroupKey(zoom HistoryZoom, ent historyEntity, ev *exprDomain) (string, error) {
	switch HistoryZoomGroupMode(zoom) {
	case HistoryZoomByEntity:
		return ent.id, nil
	case HistoryZoomByDay:
		return ent.day, nil
	case HistoryZoomByRange:
		return HistoryZoomByRange, nil
	case historyZoomByGroup:
		b := historyBindings(ev, ent.id, ent.day)
		value, err := evaluateExpr(zoom.GroupBy, ent.facts, b)
		if err != nil {
			return "", fmt.Errorf("org: history groupBy of %s: %w", ent.id, err)
		}
		return historyString(value), nil
	default:
		return "", fmt.Errorf("org: history zoom %q has unsupported grouping", zoom.Key)
	}
}

func evalHistoryTitle(zoom HistoryZoom, key, day string, entities []historyEntity, ev *exprDomain) (string, error) {
	title := strings.TrimSpace(zoom.Title)
	if title == "" {
		return key, nil
	}
	var facts map[string]any
	id := key
	if HistoryZoomGroupMode(zoom) == HistoryZoomByEntity && len(entities) == 1 {
		id = entities[0].id
		facts = entities[0].facts
	}
	b := historyBindings(ev, id, day)
	value, err := evaluateExpr(title, facts, b)
	if err != nil {
		return "", fmt.Errorf("org: history title for %s: %w", key, err)
	}
	return historyString(value), nil
}

func evalHistoryMeasures(hist *StreamHistory, ent historyEntity, ev *exprDomain) ([]HistoryMeasureValue, error) {
	b := historyBindings(ev, ent.id, ent.day)
	out := make([]HistoryMeasureValue, 0, len(hist.Measures))
	for _, m := range hist.Measures {
		mv := HistoryMeasureValue{Label: m.Label, Unit: m.Unit}
		if strings.TrimSpace(m.By) != "" {
			overVal, err := evaluateExpr(m.Over, ent.facts, b)
			if err != nil {
				return nil, fmt.Errorf("org: history measure %q over of %s: %w", m.Label, ent.id, err)
			}
			byMap := map[string]float64{}
			var sum float64
			for _, item := range historyArray(overVal) {
				keyVal, err := evaluateExpr(m.By, item, b)
				if err != nil {
					return nil, fmt.Errorf("org: history measure %q by of %s: %w", m.Label, ent.id, err)
				}
				num, err := evaluateExpr(m.Expr, item, b)
				if err != nil {
					return nil, fmt.Errorf("org: history measure %q expr of %s: %w", m.Label, ent.id, err)
				}
				f := historyFloat(num)
				byMap[historyString(keyVal)] += f
				sum += f
			}
			mv.Value = sum
			mv.By = byMap
		} else {
			val, err := evaluateExpr(m.Expr, ent.facts, b)
			if err != nil {
				return nil, fmt.Errorf("org: history measure %q of %s: %w", m.Label, ent.id, err)
			}
			mv.Value = historyFloatSum(val)
		}
		out = append(out, mv)
	}
	return out, nil
}

func historyBindings(ev *exprDomain, id, day string) ExprBindings {
	b := ev.bindings("", nil)
	b["id"] = id
	if day != "" {
		b["day"] = day
	}
	return b
}

func sumHistoryMeasures(into *[]HistoryMeasureValue, add []HistoryMeasureValue) {
	if len(*into) == 0 {
		cloned := make([]HistoryMeasureValue, len(add))
		for i, m := range add {
			cloned[i] = m
			if m.By != nil {
				cloned[i].By = mapsCloneFloat(m.By)
			}
		}
		*into = cloned
		return
	}
	for i := range *into {
		(*into)[i].Value += add[i].Value
		if len(add[i].By) == 0 {
			continue
		}
		if (*into)[i].By == nil {
			(*into)[i].By = map[string]float64{}
		}
		for k, v := range add[i].By {
			(*into)[i].By[k] += v
		}
	}
}

func historyRatiosAfter(hist *StreamHistory, measures []HistoryMeasureValue) []HistoryRatioValue {
	byLabel := make(map[string]float64, len(measures))
	for _, m := range measures {
		byLabel[m.Label] = m.Value
	}
	out := make([]HistoryRatioValue, 0, len(hist.Ratios))
	for _, r := range hist.Ratios {
		over := byLabel[r.Over]
		var v float64
		if over != 0 {
			v = byLabel[r.Of] / over
		}
		out = append(out, HistoryRatioValue{Label: r.Label, Value: v})
	}
	return out
}

func mapsCloneFloat(in map[string]float64) map[string]float64 {
	if in == nil {
		return nil
	}
	out := make(map[string]float64, len(in))
	for k, v := range in {
		out[k] = v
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

func historyString(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case fmt.Stringer:
		return t.String()
	default:
		return fmt.Sprint(t)
	}
}

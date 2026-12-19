package main

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/palette"
)

// historyQueryFromURL reads the History query from the page URL; org resolves defaults
// and bad input.
func historyQueryFromURL(qv url.Values) org.HistoryQuery {
	rows, _ := strconv.Atoi(qv.Get("rows"))
	return org.HistoryQuery{
		View:  qv.Get("view"),
		Range: qv.Get("range"),
		From:  qv.Get("from"),
		To:    qv.Get("to"),
		Rows:  rows,
	}
}

// orgHistoryQueryURL is the page URL for a History query. Only what the query sets is
// written, so a link names what changes and leaves the rest to org's defaults; it
// always stays on the History tab.
func orgHistoryQueryURL(workflowPath string, q org.HistoryQuery) string {
	vals := url.Values{orgStreamTabQueryKey: {orgStreamTabHistory}}
	for key, value := range map[string]string{"view": q.View, "range": q.Range, "from": q.From, "to": q.To} {
		if value != "" {
			vals.Set(key, value)
		}
	}
	if q.Rows > 0 {
		vals.Set("rows", strconv.Itoa(q.Rows))
	}
	return orgStreamURL(workflowPath, vals)
}

func mapOrgHistoryView(orgCfg org.OrgConfig, hist org.History, paths orgStreamPagePaths, locale string) *StreamHistoryView {
	q := hist.Query
	out := &StreamHistoryView{
		HeadingKey: "stream_history_heading",
		EmptyKey:   "stream_history_empty",
		QueryBase:  paths.HistoryBase,
		View:       q.View,
		Count:      hist.Count,
		Range:      q.Range,
		From:       q.From,
		To:         q.To,
	}
	if orgCfg.Stream == nil || orgCfg.Stream.History == nil {
		return out
	}
	h := orgCfg.Stream.History
	out.ViewOptions = orgHistoryViewOptions(h.Views, q.View, paths)
	nouns := org.EntityNouns(orgCfg, h.Entity)
	switch q.View {
	case org.HistoryViewRows:
		out.IDHeading = nouns.One
		out.SplitHeads, out.ScalarHeads, out.Legend = orgHistoryRowColumns(orgCfg, h.Show)
		out.Rows = mapOrgHistoryRows(orgCfg, hist.Rows, paths, locale)
		if hist.More && q.Rows < org.HistoryRowsCap {
			out.MoreHref = orgHistoryQueryURL(paths.HistoryBase, org.HistoryQuery{View: org.HistoryViewRows, Rows: min(q.Rows+org.HistoryRowsPageSize, org.HistoryRowsCap)})
		}
	case org.HistoryViewTotals:
		out.EmptyKey = "stream_history_empty_range"
		out.CountNoun = org.EntityNounForCount(nouns, hist.Count)
		out.Totals, out.Breakdowns = mapOrgHistoryTotals(orgCfg, hist.Totals, locale)
		for _, key := range org.HistoryRanges {
			out.Ranges = append(out.Ranges, StreamHistoryRangeView{Key: key, LabelKey: "stream_history_range_" + key, Selected: key == q.Range})
		}
	}
	return out
}

func orgHistoryViewOptions(views *org.HistoryViews, selected string, paths orgStreamPagePaths) []StreamHistoryViewOptionView {
	if views == nil {
		return nil
	}
	var out []StreamHistoryViewOptionView
	for _, v := range []struct {
		key  string
		view *org.HistoryView
	}{{org.HistoryViewRows, views.Rows}, {org.HistoryViewTotals, views.Totals}} {
		if v.view == nil {
			continue
		}
		out = append(out, StreamHistoryViewOptionView{
			Key:      v.key,
			Label:    v.view.Label,
			Selected: v.key == selected,
			Href:     orgHistoryQueryURL(paths.HistoryBase, org.HistoryQuery{View: v.key}),
		})
	}
	return out
}

// orgHistoryRowColumns lays out the rows table: every split measure first (its bar needs
// the width), then the scalar ones, both in show order. The legend is the split
// measures' catalogs, each value once, then each remainder label once.
func orgHistoryRowColumns(cfg org.OrgConfig, show []string) (split, scalar []string, legend []StreamMeasureSliceView) {
	seen := map[string]bool{}
	var rests []StreamMeasureSliceView
	for _, key := range show {
		key = strings.TrimSpace(key)
		label := cfg.Stream.Measures[key].Label
		catalog, ok := org.MeasureCatalog(cfg, key)
		if !ok {
			scalar = append(scalar, label)
			continue
		}
		split = append(split, label)
		if catalog.Rest != "" && !seen["\x00"+catalog.Rest] {
			seen["\x00"+catalog.Rest] = true
			rests = append(rests, StreamMeasureSliceView{Label: catalog.Rest, Rest: true})
		}
		for _, row := range catalog.Rows {
			if seen[row.Key] {
				continue
			}
			seen[row.Key] = true
			hue := row.Palette
			if hue == "" {
				hue = palette.Fallback
			}
			legend = append(legend, StreamMeasureSliceView{Label: row.Label, Palette: hue})
		}
	}
	return split, scalar, append(legend, rests...)
}

func mapOrgHistoryRows(cfg org.OrgConfig, rows []org.HistoryRow, paths orgStreamPagePaths, locale string) []StreamHistoryRowView {
	out := make([]StreamHistoryRowView, 0, len(rows))
	for _, row := range rows {
		href := ""
		if row.StreamInstanceID != "" && paths.DetailHref != nil {
			href = paths.DetailHref(row.StreamInstanceID)
		}
		view := StreamHistoryRowView{ID: row.EntityID, Href: href, Day: row.Day, DPPHref: row.DigitalLink}
		for _, m := range mapMeasureValues(row.Measures, locale) {
			if _, split := org.MeasureCatalog(cfg, m.Key); split {
				view.Split = append(view.Split, m)
			} else {
				view.Scalar = append(view.Scalar, m)
			}
		}
		out = append(out, view)
	}
	return out
}

// mapOrgHistoryTotals shows every measure as a tile and each split one again as a
// breakdown headed with the noun of its values. A tile carries no slices: the breakdown
// draws them.
func mapOrgHistoryTotals(cfg org.OrgConfig, totals []org.MeasureValue, locale string) (tiles, breakdowns []StreamMeasureView) {
	for _, m := range mapMeasureValues(totals, locale) {
		if catalog, split := org.MeasureCatalog(cfg, m.Key); split {
			breakdown := m
			if catalog.Noun != nil {
				breakdown.Noun = catalog.Noun.One
			}
			breakdowns = append(breakdowns, breakdown)
			m.Slices = nil
		}
		tiles = append(tiles, m)
	}
	return tiles, breakdowns
}

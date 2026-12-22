package main

import (
	"net/url"
	"strconv"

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
	plan := org.MeasurePlan(orgCfg, h.Show)
	splits := historyMeasureSplits(plan)
	switch q.View {
	case org.HistoryViewRows:
		out.IDHeading = nouns.One
		out.SplitHeads, out.ScalarHeads, out.Legend = orgHistoryRowColumns(plan)
		out.Rows = mapOrgHistoryRows(hist.Rows, splits, paths, locale)
		if hist.More && q.Rows < org.HistoryRowsCap {
			out.MoreHref = orgHistoryQueryURL(paths.HistoryBase, org.HistoryQuery{View: org.HistoryViewRows, Rows: min(q.Rows+org.HistoryRowsPageSize, org.HistoryRowsCap)})
		}
	case org.HistoryViewTotals:
		out.EmptyKey = "stream_history_empty_range"
		out.CountNoun = org.EntityNounForCount(nouns, hist.Count)
		out.Totals, out.Breakdowns = mapOrgHistoryTotals(hist.Totals, splits, locale)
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
	}{{org.HistoryViewTotals, views.Totals}, {org.HistoryViewRows, views.Rows}} {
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
func orgHistoryRowColumns(plan []org.MeasureLayout) (split, scalar []string, legend []StreamMeasureSliceView) {
	seen := map[string]bool{}
	var rests []StreamMeasureSliceView
	for _, m := range plan {
		catalog := m.Split
		if catalog == nil {
			scalar = append(scalar, m.Label)
			continue
		}
		split = append(split, m.Label)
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

func historyMeasureSplits(plan []org.MeasureLayout) map[string]*org.MeasureSplit {
	splits := map[string]*org.MeasureSplit{}
	for _, m := range plan {
		if m.Split != nil {
			splits[m.Key] = m.Split
		}
	}
	return splits
}

func mapOrgHistoryRows(rows []org.HistoryRow, splits map[string]*org.MeasureSplit, paths orgStreamPagePaths, locale string) []StreamHistoryRowView {
	out := make([]StreamHistoryRowView, 0, len(rows))
	for _, row := range rows {
		href := ""
		if row.StreamInstanceID != "" && paths.DetailHref != nil {
			href = paths.DetailHref(row.StreamInstanceID)
		}
		view := StreamHistoryRowView{ID: row.EntityID, Href: href, Day: row.Day, DPPHref: row.DigitalLink}
		for _, m := range mapMeasureValues(row.Measures, locale) {
			if splits[m.Key] != nil {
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
func mapOrgHistoryTotals(totals []org.MeasureValue, splits map[string]*org.MeasureSplit, locale string) (tiles, breakdowns []StreamMeasureView) {
	for _, m := range mapMeasureValues(totals, locale) {
		if catalog := splits[m.Key]; catalog != nil {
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

// StreamHistoryView is the Org present-board History (Storico) section: one view at a
// time, rows (paged) or totals (over a range).
type StreamHistoryView struct {
	HeadingKey  string
	EmptyKey    string
	QueryBase   string // base of the hx-get and link addresses
	ViewOptions []StreamHistoryViewOptionView
	View        string // rows | totals
	// Rows view: the table's headers and legend, then its rows, split measures first.
	IDHeading   string
	SplitHeads  []string
	ScalarHeads []string
	Legend      []StreamMeasureSliceView
	Rows        []StreamHistoryRowView
	MoreHref    string // empty when no further rows remain
	// Totals view: every shown measure as a tile, the split ones again as breakdowns.
	Totals     []StreamMeasureView
	Breakdowns []StreamMeasureView
	Count      int
	CountNoun  string
	Range      string
	Ranges     []StreamHistoryRangeView
	From       string
	To         string
}

// StreamHistoryViewOptionView is one History view control (rows|totals).
type StreamHistoryViewOptionView struct {
	Key      string // rows | totals
	Label    string // Config view label (verbatim; never a message key)
	Selected bool
	Href     string
}

// StreamHistoryRangeView is one range preset of the totals view.
type StreamHistoryRangeView struct {
	Key      string
	LabelKey string
	Selected bool
}

// StreamHistoryRowView is one closed entity. Href is its stream instance's timeline,
// DPPHref its Digital Link (empty until issued).
type StreamHistoryRowView struct {
	ID      string
	Href    string
	Day     string
	DPPHref string
	Split   []StreamMeasureView
	Scalar  []StreamMeasureView
}

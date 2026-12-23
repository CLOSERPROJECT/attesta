package stages

import (
	"net/url"
	"strconv"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/palette"
)

// historyView is the Org present-board History (Storico) section: one view at a
// time, rows (paged) or totals (over a range).
type historyView struct {
	HeadingKey  string
	EmptyKey    string
	QueryBase   string // base of the hx-get and link addresses
	ViewOptions []historyOptionView
	View        string // rows | totals
	// Rows view: the table's headers and legend, then its rows, split measures first.
	IDHeading   string
	SplitHeads  []string
	ScalarHeads []string
	Legend      []measureSliceView
	Rows        []historyRowView
	MoreHref    string // empty when no further rows remain
	// Totals view: every shown measure as a tile, the split ones again as breakdowns.
	Totals     []measureView
	Breakdowns []measureView
	Count      int
	CountNoun  string
	Range      string
	Ranges     []historyRangeView
	From       string
	To         string
}

type historyOptionView struct {
	Key      string // rows | totals
	Label    string // Config view label (verbatim; never a message key)
	Selected bool
	Href     string
}

type historyRangeView struct {
	Key      string
	LabelKey string
	Selected bool
}

// historyRowView is one closed entity. Href is its stream instance's timeline,
// DPPHref its Digital Link (empty until issued).
type historyRowView struct {
	ID      string
	Href    string
	Day     string
	DPPHref string
	Split   []measureView
	Scalar  []measureView
}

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

// historyHref is the page URL for a History query. Only what the query sets is
// written, so a link names what changes and leaves the rest to org's defaults; it
// always stays on the History tab.
func historyHref(stageHref string, q org.HistoryQuery) string {
	vals := url.Values{tabQueryKey: {tabHistory}}
	for key, value := range map[string]string{"view": q.View, "range": q.Range, "from": q.From, "to": q.To} {
		if value != "" {
			vals.Set(key, value)
		}
	}
	if q.Rows > 0 {
		vals.Set("rows", strconv.Itoa(q.Rows))
	}
	return stageHref + "/?" + vals.Encode()
}

func mapHistory(orgCfg org.OrgConfig, hist org.History, paths stagePaths, locale string) *historyView {
	q := hist.Query
	out := &historyView{
		HeadingKey: "stream_history_heading",
		EmptyKey:   "stream_history_empty",
		QueryBase:  paths.Stage,
		View:       q.View,
		Count:      hist.Count,
		Range:      q.Range,
		From:       q.From,
		To:         q.To,
	}
	h := orgCfg.Stream.History
	out.ViewOptions = historyOptions(h.Views, q.View, paths)
	nouns := org.EntityNouns(orgCfg, h.Entity)
	plan := org.MeasurePlan(orgCfg, h.Show)
	splits := historyMeasureSplits(plan)
	switch q.View {
	case org.HistoryViewRows:
		out.IDHeading = nouns.One
		out.SplitHeads, out.ScalarHeads, out.Legend = historyRowColumns(plan)
		out.Rows = mapHistoryRows(hist.Rows, splits, paths, locale)
		if hist.More && q.Rows < org.HistoryRowsCap {
			out.MoreHref = historyHref(paths.Stage, org.HistoryQuery{View: org.HistoryViewRows, Rows: min(q.Rows+org.HistoryRowsPageSize, org.HistoryRowsCap)})
		}
	case org.HistoryViewTotals:
		out.EmptyKey = "stream_history_empty_range"
		out.CountNoun = org.EntityNounForCount(nouns, hist.Count)
		out.Totals, out.Breakdowns = mapHistoryTotals(hist.Totals, splits, locale)
		for _, key := range org.HistoryRanges {
			out.Ranges = append(out.Ranges, historyRangeView{Key: key, LabelKey: "stream_history_range_" + key, Selected: key == q.Range})
		}
	}
	return out
}

func historyOptions(views *org.HistoryViews, selected string, paths stagePaths) []historyOptionView {
	if views == nil {
		return nil
	}
	var out []historyOptionView
	for _, v := range []struct {
		key  string
		view *org.HistoryView
	}{{org.HistoryViewTotals, views.Totals}, {org.HistoryViewRows, views.Rows}} {
		if v.view == nil {
			continue
		}
		out = append(out, historyOptionView{
			Key:      v.key,
			Label:    v.view.Label,
			Selected: v.key == selected,
			Href:     historyHref(paths.Stage, org.HistoryQuery{View: v.key}),
		})
	}
	return out
}

// historyRowColumns lays out the rows table: every split measure first (its bar needs
// the width), then the scalar ones, both in show order. The legend is the split
// measures' catalogs, each value once, then each remainder label once.
func historyRowColumns(plan []org.MeasureLayout) (split, scalar []string, legend []measureSliceView) {
	seen := map[string]bool{}
	var rests []measureSliceView
	for _, m := range plan {
		catalog := m.Split
		if catalog == nil {
			scalar = append(scalar, m.Label)
			continue
		}
		split = append(split, m.Label)
		if catalog.Rest != "" && !seen["\x00"+catalog.Rest] {
			seen["\x00"+catalog.Rest] = true
			rests = append(rests, measureSliceView{Label: catalog.Rest, Rest: true})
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
			legend = append(legend, measureSliceView{Label: row.Label, Palette: hue})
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

func mapHistoryRows(rows []org.HistoryRow, splits map[string]*org.MeasureSplit, paths stagePaths, locale string) []historyRowView {
	out := make([]historyRowView, 0, len(rows))
	for _, row := range rows {
		href := ""
		if row.StreamInstanceID != "" {
			href = paths.Instance(row.StreamInstanceID)
		}
		view := historyRowView{ID: row.EntityID, Href: href, Day: row.Day, DPPHref: row.DigitalLink}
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

// mapHistoryTotals shows every measure as a tile and each split one again as a
// breakdown headed with the noun of its values. A tile carries no slices: the breakdown
// draws them.
func mapHistoryTotals(totals []org.MeasureValue, splits map[string]*org.MeasureSplit, locale string) (tiles, breakdowns []measureView) {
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

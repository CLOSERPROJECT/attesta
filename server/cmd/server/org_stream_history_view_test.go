package main

import (
	"net/url"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

// historyViewCfg is a stream whose History shows a split measure, a scalar one and a
// ratio, over lots whose containers split by material.
func historyViewCfg(t *testing.T) org.OrgConfig {
	t.Helper()
	cfg, err := org.LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func historyViewRow(id, instance string) org.HistoryRow {
	return org.HistoryRow{
		EntityID: id, Day: "2026-03-11", StreamInstanceID: instance,
		Measures: []org.MeasureValue{
			{Key: "netto", Label: "Netto", Unit: org.MeasureUnitKg, Value: 1000, Defined: true},
			{Key: "recuperato", Label: "Recuperato", Unit: org.MeasureUnitKg, Value: 800, Defined: true, Slices: []org.MeasureSlice{
				{Key: "glass", Label: "Vetro", Palette: "cyan", Value: 600, Share: 0.75},
				{Key: "alu", Label: "Alluminio", Value: 200, Share: 0.25},
			}},
			{Key: "resa", Label: "Resa", Unit: org.MeasureUnitPercent, Value: 0.8, Defined: true},
		},
	}
}

func TestMapOrgHistoryViewRowsSplitMeasuresFirstAndLegend(t *testing.T) {
	cfg := historyViewCfg(t)
	hist := org.History{
		Query: org.HistoryQuery{View: org.HistoryViewRows, Rows: 20},
		Rows:  []org.HistoryRow{historyViewRow("CO-1", "261102-1")},
	}
	view := mapOrgHistoryView(cfg, hist, appOrgStreamPageMode("pv-recovery", "/my/streams/pv-recovery").Paths, "en")
	if view.IDHeading != "lotto" {
		t.Fatalf("id heading = %q, want the history entity's noun", view.IDHeading)
	}
	if strings.Join(view.SplitHeads, ",") != "Recuperato" || strings.Join(view.ScalarHeads, ",") != "Netto,Resa" {
		t.Fatalf("heads split=%v scalar=%v, want split measures first", view.SplitHeads, view.ScalarHeads)
	}
	if len(view.Legend) == 0 || view.Legend[0].Palette == "" {
		t.Fatalf("legend = %#v, want the material catalog with a palette each", view.Legend)
	}
	row := view.Rows[0]
	if len(row.Split) != 1 || row.Split[0].Key != "recuperato" || len(row.Scalar) != 2 || row.Scalar[0].Key != "netto" || row.Scalar[1].Value != "80%" {
		t.Fatalf("row = %#v", row)
	}
	if row.Href != org.AppOrgInstancePath("pv-recovery", "261102-1") {
		t.Fatalf("row href = %q, want the instance timeline", row.Href)
	}
	if view.Range != "" || len(view.Ranges) != 0 {
		t.Fatalf("the rows view has no range picker: %#v", view)
	}
}

func TestMapOrgHistoryViewSplitMeasureWithNoSlicesStaysInSplitColumn(t *testing.T) {
	cfg := historyViewCfg(t)
	row := historyViewRow("CO-1", "261102-1")
	for i := range row.Measures {
		row.Measures[i].Slices = nil
	}
	hist := org.History{Query: org.HistoryQuery{View: org.HistoryViewRows, Rows: 20}, Rows: []org.HistoryRow{row}}
	view := mapOrgHistoryView(cfg, hist, appOrgStreamPageMode("pv-recovery", "/my/streams/pv-recovery").Paths, "en")
	got := view.Rows[0]
	if len(got.Split) != 1 || got.Split[0].Key != "recuperato" || len(got.Scalar) != 2 {
		t.Fatalf("a split measure over an empty window keeps its column: %#v", got)
	}
}

func TestMapOrgHistoryViewRowLinksFollowPaths(t *testing.T) {
	cfg := historyViewCfg(t)
	hist := org.History{
		Query: org.HistoryQuery{View: org.HistoryViewRows},
		Rows:  []org.HistoryRow{historyViewRow("L1", "inst-1")},
	}
	hist.Rows[0].DigitalLink = "https://example.test/dl/L1"
	app := mapOrgHistoryView(cfg, hist, appOrgStreamPageMode("pv-recovery", "/my/streams/pv-recovery").Paths, "en")
	if app.Rows[0].DPPHref != "https://example.test/dl/L1" || app.Rows[0].Href != org.AppOrgInstancePath("pv-recovery", "inst-1") {
		t.Fatalf("app row = %#v", app.Rows[0])
	}
	if app.QueryBase != "/my/streams/pv-recovery" {
		t.Fatalf("app QueryBase = %q", app.QueryBase)
	}
	adminBase := "/admin/orgs/feragame/streams/pv-recovery"
	admin := mapOrgHistoryView(cfg, hist, adminOrgStreamPageMode("feragame", "pv-recovery", adminBase).Paths, "en")
	if want := adminOrgStreamInstancePath("feragame", "pv-recovery", "inst-1"); admin.Rows[0].Href != want {
		t.Fatalf("admin row href = %q, want %q", admin.Rows[0].Href, want)
	}
	if admin.QueryBase != adminBase {
		t.Fatalf("admin QueryBase = %q", admin.QueryBase)
	}
	none := mapOrgHistoryView(cfg, hist, orgStreamPagePaths{}, "en")
	if none.Rows[0].Href != "" {
		t.Fatalf("nil DetailHref must omit the row link, got %q", none.Rows[0].Href)
	}
	noInstance := historyViewRow("L2", "")
	hist.Rows = []org.HistoryRow{noInstance}
	if got := mapOrgHistoryView(cfg, hist, appOrgStreamPageMode("pv-recovery", "/my/streams/pv-recovery").Paths, "en"); got.Rows[0].Href != "" {
		t.Fatalf("a row with no stream instance has no link, got %q", got.Rows[0].Href)
	}
}

func TestMapOrgHistoryViewMoreHrefKeepsTabAndCaps(t *testing.T) {
	cfg := historyViewCfg(t)
	base := "/my/streams/pv-recovery"
	paths := appOrgStreamPageMode("pv-recovery", base).Paths
	hist := org.History{Query: org.HistoryQuery{View: org.HistoryViewRows, Rows: 20}, Rows: []org.HistoryRow{historyViewRow("L1", "")}, More: true}
	got := mapOrgHistoryView(cfg, hist, paths, "en")
	if want := base + "/?rows=40&tab=history&view=rows"; got.MoreHref != want {
		t.Fatalf("MoreHref = %q, want %q", got.MoreHref, want)
	}
	hist.Query.Rows = org.HistoryRowsCap
	if got := mapOrgHistoryView(cfg, hist, paths, "en"); got.MoreHref != "" {
		t.Fatalf("no more link at the cap, got %q", got.MoreHref)
	}
	hist.Query.Rows, hist.More = 20, false
	if got := mapOrgHistoryView(cfg, hist, paths, "en"); got.MoreHref != "" {
		t.Fatalf("no more link when nothing remains, got %q", got.MoreHref)
	}
}

func TestMapOrgHistoryViewTotalsTilesBreakdownsAndRange(t *testing.T) {
	cfg := historyViewCfg(t)
	row := historyViewRow("", "")
	hist := org.History{
		Query:  org.HistoryQuery{View: org.HistoryViewTotals, Range: org.HistoryRange7Days, From: "2026-03-06", To: "2026-03-12"},
		Totals: row.Measures,
		Count:  3,
	}
	view := mapOrgHistoryView(cfg, hist, appOrgStreamPageMode("pv-recovery", "/my/streams/pv-recovery").Paths, "it")
	if len(view.Totals) != 3 || view.Totals[1].Value != "0,8 t" || len(view.Totals[1].Slices) != 0 {
		t.Fatalf("tiles = %#v, want every measure with no slices", view.Totals)
	}
	if len(view.Breakdowns) != 1 || view.Breakdowns[0].Noun != "materiale" || len(view.Breakdowns[0].Slices) != 2 {
		t.Fatalf("breakdowns = %#v, want the split measure with its catalog noun", view.Breakdowns)
	}
	if s := view.Breakdowns[0].Slices[0]; s.Share != "75%" || s.Width != 75 || s.Palette != "cyan" {
		t.Fatalf("slice = %#v", s)
	}
	if view.Breakdowns[0].Slices[1].Palette != "fallback" {
		t.Fatalf("a slice without a catalog color falls back, got %#v", view.Breakdowns[0].Slices[1])
	}
	if view.CountNoun != "lotti" || view.Count != 3 || view.EmptyKey != "stream_history_empty_range" {
		t.Fatalf("count = %d %q empty = %q", view.Count, view.CountNoun, view.EmptyKey)
	}
	if len(view.Ranges) != len(org.HistoryRanges) || !view.Ranges[1].Selected || view.Ranges[1].Key != "7d" || view.Ranges[0].Selected {
		t.Fatalf("ranges = %#v", view.Ranges)
	}
	if len(view.Rows) != 0 || view.MoreHref != "" {
		t.Fatalf("the totals view has no rows: %#v", view)
	}
	hist.Count = 1
	if got := mapOrgHistoryView(cfg, hist, appOrgStreamPageMode("pv-recovery", "/my/streams/pv-recovery").Paths, "it"); got.CountNoun != "lotto" {
		t.Fatalf("count noun for one = %q", got.CountNoun)
	}
}

func TestMapOrgHistoryViewOptionsFromConfig(t *testing.T) {
	cfg := org.OrgConfig{Stream: &org.StreamConfig{History: &org.StreamHistory{
		Views: &org.HistoryViews{
			Rows:   &org.HistoryView{Label: "Lotto"},
			Totals: &org.HistoryView{Label: "Periodo"},
		},
	}}}
	adminBase := "/admin/orgs/feragame/streams/pv-recovery"
	paths := adminOrgStreamPageMode("feragame", "pv-recovery", adminBase).Paths
	view := mapOrgHistoryView(cfg, org.History{Query: org.HistoryQuery{View: org.HistoryViewRows}}, paths, "en")
	if len(view.ViewOptions) != 2 {
		t.Fatalf("view options = %#v", view.ViewOptions)
	}
	rows, totals := view.ViewOptions[0], view.ViewOptions[1]
	if rows.Key != "rows" || rows.Label != "Lotto" || !rows.Selected || rows.Href != adminBase+"/?tab=history&view=rows" {
		t.Fatalf("rows option = %#v", rows)
	}
	if totals.Key != "totals" || totals.Label != "Periodo" || totals.Selected || totals.Href != adminBase+"/?tab=history&view=totals" {
		t.Fatalf("totals option = %#v", totals)
	}
	selected := mapOrgHistoryView(cfg, org.History{Query: org.HistoryQuery{View: org.HistoryViewTotals}}, paths, "en")
	if !selected.ViewOptions[1].Selected || selected.ViewOptions[0].Selected {
		t.Fatalf("selected totals = %#v", selected.ViewOptions)
	}
}

func TestHistoryQueryFromURL(t *testing.T) {
	qv, err := url.ParseQuery("view=totals&range=custom&from=2026-03-01&to=2026-03-04&rows=40")
	if err != nil {
		t.Fatal(err)
	}
	want := org.HistoryQuery{View: "totals", Range: "custom", From: "2026-03-01", To: "2026-03-04", Rows: 40}
	if got := historyQueryFromURL(qv); got != want {
		t.Fatalf("historyQueryFromURL = %#v, want %#v", got, want)
	}
	if got := historyQueryFromURL(url.Values{"rows": {"many"}}); got.Rows != 0 {
		t.Fatalf("a bad row count is left to org's default, got %d", got.Rows)
	}
}

func TestOrgHistoryLegendListsRestLast(t *testing.T) {
	cfg := historyViewCfg(t)
	_, _, legend := orgHistoryRowColumns(org.MeasurePlan(cfg, cfg.Stream.History.Show))
	if len(legend) < 2 {
		t.Fatalf("legend = %#v", legend)
	}
	last := legend[len(legend)-1]
	if !last.Rest || last.Label != "Non recuperato" || last.Palette != "" {
		t.Fatalf("last legend entry = %#v, want the neutral remainder", last)
	}
	for _, e := range legend[:len(legend)-1] {
		if e.Rest {
			t.Fatalf("only the last entry is the remainder: %#v", legend)
		}
	}
}

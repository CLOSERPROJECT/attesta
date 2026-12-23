package stages

import (
	"bytes"
	"net/url"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/palette"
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
	view := mapHistory(cfg, hist, memberMode(org.FeragameScope()).Paths, "en")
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
	view := mapHistory(cfg, hist, memberMode(org.FeragameScope()).Paths, "en")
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
	app := mapHistory(cfg, hist, memberMode(org.FeragameScope()).Paths, "en")
	if app.Rows[0].DPPHref != "https://example.test/dl/L1" || app.Rows[0].Href != org.AppOrgInstancePath("pv-recovery", "inst-1") {
		t.Fatalf("app row = %#v", app.Rows[0])
	}
	if app.QueryBase != "/my/streams/pv-recovery" {
		t.Fatalf("app QueryBase = %q", app.QueryBase)
	}
	adminBase := "/admin/streams/org/feragame/pv-recovery"
	admin := mapHistory(cfg, hist, readOnlyMode(org.FeragameScope()).Paths, "en")
	if want := readOnlyInstancePath(org.FeragameScope(), "inst-1"); admin.Rows[0].Href != want {
		t.Fatalf("admin row href = %q, want %q", admin.Rows[0].Href, want)
	}
	if admin.QueryBase != adminBase {
		t.Fatalf("admin QueryBase = %q", admin.QueryBase)
	}
	noInstance := historyViewRow("L2", "")
	hist.Rows = []org.HistoryRow{noInstance}
	if got := mapHistory(cfg, hist, memberMode(org.FeragameScope()).Paths, "en"); got.Rows[0].Href != "" {
		t.Fatalf("a row with no stream instance has no link, got %q", got.Rows[0].Href)
	}
}

func TestMapOrgHistoryViewMoreHrefKeepsTabAndCaps(t *testing.T) {
	cfg := historyViewCfg(t)
	base := "/my/streams/pv-recovery"
	paths := memberMode(org.FeragameScope()).Paths
	hist := org.History{Query: org.HistoryQuery{View: org.HistoryViewRows, Rows: 20}, Rows: []org.HistoryRow{historyViewRow("L1", "")}, More: true}
	got := mapHistory(cfg, hist, paths, "en")
	if want := base + "/?rows=40&tab=history&view=rows"; got.MoreHref != want {
		t.Fatalf("MoreHref = %q, want %q", got.MoreHref, want)
	}
	hist.Query.Rows = org.HistoryRowsCap
	if got := mapHistory(cfg, hist, paths, "en"); got.MoreHref != "" {
		t.Fatalf("no more link at the cap, got %q", got.MoreHref)
	}
	hist.Query.Rows, hist.More = 20, false
	if got := mapHistory(cfg, hist, paths, "en"); got.MoreHref != "" {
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
	view := mapHistory(cfg, hist, memberMode(org.FeragameScope()).Paths, "it")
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
	if got := mapHistory(cfg, hist, memberMode(org.FeragameScope()).Paths, "it"); got.CountNoun != "lotto" {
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
	adminBase := "/admin/streams/org/feragame/pv-recovery"
	paths := readOnlyMode(org.FeragameScope()).Paths
	view := mapHistory(cfg, org.History{Query: org.HistoryQuery{View: org.HistoryViewRows}}, paths, "en")
	if len(view.ViewOptions) != 2 {
		t.Fatalf("view options = %#v", view.ViewOptions)
	}
	totals, rows := view.ViewOptions[0], view.ViewOptions[1]
	if rows.Key != "rows" || rows.Label != "Lotto" || !rows.Selected || rows.Href != adminBase+"/?tab=history&view=rows" {
		t.Fatalf("rows option = %#v", rows)
	}
	if totals.Key != "totals" || totals.Label != "Periodo" || totals.Selected || totals.Href != adminBase+"/?tab=history&view=totals" {
		t.Fatalf("totals option = %#v", totals)
	}
	selected := mapHistory(cfg, org.History{Query: org.HistoryQuery{View: org.HistoryViewTotals}}, paths, "en")
	if !selected.ViewOptions[0].Selected || selected.ViewOptions[1].Selected {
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
	_, _, legend := historyRowColumns(org.MeasurePlan(cfg, cfg.Stream.History.Show))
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

func renderHistoryTemplate(t *testing.T, name string, data any) string {
	t.Helper()
	var out bytes.Buffer
	if err := stageVisitor(t, "en").ExecuteTemplate(&out, name, data); err != nil {
		t.Fatalf("render %s: %v", name, err)
	}
	return out.String()
}

func TestStreamHistoryRowsTemplateColumnsBarAndDPP(t *testing.T) {
	body := renderHistoryTemplate(t, "stream_history_rows", historyView{
		IDHeading:   "lotto",
		SplitHeads:  []string{"Recuperato"},
		ScalarHeads: []string{"Netto", "Resa"},
		Legend:      []measureSliceView{{Label: "Vetro", Palette: "cyan"}, {Label: "Alluminio", Palette: "fallback"}},
		Rows: []historyRowView{{
			ID: "CO-261102-1", Href: "/app/pv-recovery/i/261102-1", Day: "2026-12-16", DPPHref: "https://example.test/dl/CO-261102-1",
			Split: []measureView{{Key: "recuperato", Label: "Recuperato", Value: "0.8 t", Slices: []measureSliceView{
				{Label: "Vetro", Palette: "cyan", Value: "0.6 t", Share: "75%", Width: 75},
				{Label: "Alluminio", Palette: "fallback", Value: "0.2 t", Share: "25%", Width: 25},
			}}},
			Scalar: []measureView{{Key: "netto", Label: "Netto", Value: "1.0 t"}, {Key: "resa", Label: "Resa", Value: "80%"}},
		}},
	})
	for _, want := range []string{
		`<th scope="col">lotto</th>`,
		`<th scope="col">Recuperato</th>`,
		`<th scope="col">Netto</th>`,
		`data-label="Netto">1.0 t</td>`,
		`data-label="Resa">80%</td>`,
		`href="/app/pv-recovery/i/261102-1"`,
		`<time datetime="2026-12-16" title="2026-12-16">16 Dec</time>`,
		`data-role-palette="cyan"`,
		`style="--share: 75%"`,
		"0.6 t",
		"1.0 t",
		"80%",
		`class="stream-dpp-badge" href="https://example.test/dl/CO-261102-1"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rows, got: %s", want, body)
		}
	}
	// Split columns come before scalar ones, and the legend names what the bar's colors mean.
	if strings.Index(body, "Recuperato") > strings.Index(body, "Netto") {
		t.Fatalf("split measure must precede scalar measures: %s", body)
	}
	if !strings.Contains(body, "stream-measure-legend-item") || !strings.Contains(body, ">Vetro<") {
		t.Fatalf("legend missing: %s", body)
	}
}

func TestStreamHistoryRowsTemplateDashWithoutDigitalLink(t *testing.T) {
	body := renderHistoryTemplate(t, "stream_history_rows", historyView{
		IDHeading: "lotto",
		Rows:      []historyRowView{{ID: "CO-1", Day: "2026-01-05"}},
	})
	if strings.Contains(body, "stream-dpp-badge") || !strings.Contains(body, "—") {
		t.Fatalf("a row without a Digital Link shows a dash, got: %s", body)
	}
	if strings.Contains(body, "<a href") {
		t.Fatalf("a row without an instance has an unlinked id, got: %s", body)
	}
	if !strings.Contains(body, ">5 Jan<") {
		t.Fatalf("short day must drop the leading zero, got: %s", body)
	}
}

func TestStreamHistoryRowsLoadMoreKeepsTab(t *testing.T) {
	more := "/my/streams/pv-recovery/?rows=40&tab=history&view=rows"
	body := renderHistoryTemplate(t, "stream_history_rows", historyView{
		Rows:     []historyRowView{{ID: "L1"}},
		MoreHref: more,
	})
	for _, want := range []string{
		`hx-get="` + strings.ReplaceAll(more, "&", "&amp;") + `"`,
		`hx-target="#stream-dashboard-results"`,
		`hx-push-url="true"`,
		"Load more",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in load more, got: %s", want, body)
		}
	}
	if strings.Contains(renderHistoryTemplate(t, "stream_history_rows", historyView{Rows: []historyRowView{{ID: "L1"}}}), "stream-history-more") {
		t.Fatal("no load more link without MoreHref")
	}
}

func TestStreamHistoryTotalsTemplateKPIsAndBreakdown(t *testing.T) {
	body := renderHistoryTemplate(t, "stream_history_totals", historyView{
		Totals: []measureView{{Label: "Netto", Value: "12.0 t"}, {Label: "Resa", Value: "—"}},
		Breakdowns: []measureView{{
			Label: "Recuperato", Noun: "materiale",
			Slices: []measureSliceView{{Label: "Vetro", Palette: "cyan", Value: "0.6 t", Share: "75%", Width: 75}},
		}, {
			Label:  "Scarto",
			Slices: []measureSliceView{{Label: "X", Palette: "fallback", Value: "1 kg", Share: "100%", Width: 100}},
		}},
	})
	for _, want := range []string{
		`class="stream-history-total-label">Netto<`,
		`class="stream-history-total-value">12.0 t<`,
		"Recuperato by materiale",
		`style="--share: 75%"`,
		`class="stream-history-breakdown-share">75%<`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in totals, got: %s", want, body)
		}
	}
	if !strings.Contains(body, "Scarto") || strings.Contains(body, "Scarto by") {
		t.Fatalf("a breakdown with no noun is headed with the measure label alone, got: %s", body)
	}
}

func TestHistoryOffersOnlyTheViewsThatConfigNames(t *testing.T) {
	paths := memberMode(org.FeragameScope()).Paths
	if got := historyOptions(nil, "", paths); len(got) != 0 {
		t.Fatalf("options without views = %#v", got)
	}
	got := historyOptions(&org.HistoryViews{Rows: &org.HistoryView{Label: "Lots"}}, "", paths)
	if len(got) != 1 || got[0].Key != org.HistoryViewRows {
		t.Fatalf("options = %#v, want rows only", got)
	}
}

func TestHistoryLegendNamesAValueOnceAndGivesItAColour(t *testing.T) {
	split := &org.MeasureSplit{Rows: []org.CatalogBreakdownRow{{Key: "glass", Label: "Glass"}}}
	columns, _, legend := historyRowColumns([]org.MeasureLayout{{Label: "In", Split: split}, {Label: "Out", Split: split}})
	if len(columns) != 2 || len(legend) != 1 || legend[0].Palette != palette.Fallback {
		t.Fatalf("columns = %v, legend = %#v", columns, legend)
	}
}

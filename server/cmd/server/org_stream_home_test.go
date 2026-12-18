package main

import (
	"net/url"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func TestAppOrgStreamPageModeKeepsDetailAndPreview(t *testing.T) {
	m := appOrgStreamPageMode("pv-recovery", "/my/streams/pv-recovery")
	if m.Observer {
		t.Fatal("app mode must not force observer projection")
	}
	if m.Paths.PreviewHref == nil || m.Paths.DetailHref == nil {
		t.Fatal("app mode must expose detail and preview hrefs")
	}
	if m.Paths.HistoryBase != "/my/streams/pv-recovery" {
		t.Fatalf("app mode must wire history query paths: %#v", m.Paths)
	}
}

func TestAdminOrgStreamPageModeCouplesObserverAndReadOnlyPaths(t *testing.T) {
	m := adminOrgStreamPageMode("feragame", "pv-recovery", "/admin/orgs/feragame/streams/pv-recovery")
	if !m.Observer {
		t.Fatal("admin mode must force observer projection")
	}
	if m.Paths.PreviewHref != nil {
		t.Fatal("admin mode must omit the preview href")
	}
	if m.Paths.DetailHref == nil {
		t.Fatal("admin mode still needs instance detail hrefs")
	}
	if m.Paths.HistoryBase != "/admin/orgs/feragame/streams/pv-recovery" {
		t.Fatalf("admin mode must wire history query paths: %#v", m.Paths)
	}
}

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

func TestMapOrgActNowViewGroupHeadingsAndEmptyKeys(t *testing.T) {
	paths := appOrgStreamPageMode("pv-recovery", "/my/streams/pv-recovery").Paths
	board := org.ActNow{Groups: []org.ActNowGroup{
		{Kind: org.ActNowGroupNow, Cards: []org.ActNowCard{{InstanceID: "T1", Noun: "Camion"}}},
		{Kind: org.ActNowGroupLater, Cards: []org.ActNowCard{{InstanceID: "T2"}}},
	}}
	view := mapOrgActNowView(board, paths, false, "en")
	if len(view.Groups) != 2 || view.Groups[0].HeadingKey != "stream_act_now_group_now" || view.Groups[0].Later ||
		view.Groups[1].HeadingKey != "stream_act_now_group_later" || !view.Groups[1].Later || !view.Groups[1].Cards[0].Later {
		t.Fatalf("groups = %#v", view.Groups)
	}
	if view.EmptyKey != "stream_act_now_empty" {
		t.Fatalf("empty key = %q", view.EmptyKey)
	}
	if want := org.AppOrgInstancePath("pv-recovery", "T1"); view.Groups[0].Cards[0].Href != want {
		t.Fatalf("card href = %q, want the instance timeline %q", view.Groups[0].Cards[0].Href, want)
	}

	open := mapOrgActNowView(org.ActNow{Groups: []org.ActNowGroup{{Kind: org.ActNowGroupOpen, Cards: []org.ActNowCard{{InstanceID: "T1"}}}}},
		adminOrgStreamPageMode("feragame", "pv-recovery", "/admin/streams/org/feragame/pv-recovery").Paths, true, "en")
	if open.Groups[0].HeadingKey != "" || open.Groups[0].Later || open.EmptyKey != "stream_act_now_empty_observer" {
		t.Fatalf("observer view = %#v", open)
	}
	if want := adminOrgStreamInstancePath("feragame", "pv-recovery", "T1"); open.Groups[0].Cards[0].Href != want {
		t.Fatalf("admin card href = %q, want %q", open.Groups[0].Cards[0].Href, want)
	}
}

func TestMapOrgActNowViewNilDetailHrefOmitsLink(t *testing.T) {
	act := mapOrgActNowView(org.ActNow{Groups: []org.ActNowGroup{
		{Kind: org.ActNowGroupNow, Cards: []org.ActNowCard{{InstanceID: "inst-1", Noun: "Truck"}}},
	}}, orgStreamPagePaths{}, false, "en")
	if got := act.Groups[0].Cards[0].Href; got != "" {
		t.Fatalf("nil DetailHref must omit the card link, got %q", got)
	}
}

func TestMapOrgActNowCardMeasuresChipsAndForYou(t *testing.T) {
	card := mapOrgActNowCard(org.ActNowCard{
		InstanceID: "T1", Noun: "Camion", MemberCount: 2, MemberNoun: "lotti",
		Totals: []org.MeasureValue{{Key: "netto", Label: "Netto", Unit: org.MeasureUnitKg, Value: 1750, Defined: true}},
		Members: []org.ActNowMember{
			{ID: "L1", Status: "done"},
			{ID: "L2", Status: "todo", Progress: &org.MeasureProgress{Done: 3, Total: 4, Label: "bancali"}},
		},
		ForYou: []org.ActNowTask{{Title: "Pesa", Count: 2}},
	}, false, orgStreamPagePaths{}, "it")
	if card.MemberNoun != "Lotti" || card.Totals[0].Value != "1,8 t" || card.Members[0].Progress != "" || card.Members[1].Progress != "3/4 bancali" || card.Members[1].Status != "todo" {
		t.Fatalf("card = %#v", card)
	}
	if len(card.ForYou) != 1 || card.ForYou[0].Count != 2 {
		t.Fatalf("for you = %#v", card.ForYou)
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

func streamCfgWithHistory(withHistory bool) org.OrgConfig {
	cfg := org.OrgConfig{Stream: &org.StreamConfig{}}
	if withHistory {
		cfg.Stream.History = &org.StreamHistory{}
	}
	return cfg
}

func TestOrgStreamTabDefaultsToActNow(t *testing.T) {
	cfg := streamCfgWithHistory(true)
	for _, raw := range []string{"", "tab=", "tab=bogus", "tab=act-now", "view=totals"} {
		qv, err := url.ParseQuery(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := orgStreamTab(cfg, orgStreamPagePaths{}, qv); got != "" {
			t.Fatalf("orgStreamTab(%q) = %q, want Act now", raw, got)
		}
	}
	if got := orgStreamTab(cfg, orgStreamPagePaths{}, url.Values{"tab": {"history"}}); got != orgStreamTabHistory {
		t.Fatalf("tab=history = %q", got)
	}
}

func TestOrgStreamTabHistoryRequiresConfiguredHistory(t *testing.T) {
	for _, cfg := range []org.OrgConfig{streamCfgWithHistory(false), {}} {
		if got := orgStreamTab(cfg, orgStreamPagePaths{}, url.Values{"tab": {"history"}}); got != "" {
			t.Fatalf("tab=history without stream.history = %q, want Act now", got)
		}
	}
}

func TestOrgStreamTabPastInstancesRequiresHrefs(t *testing.T) {
	cfg := streamCfgWithHistory(true)
	qv := url.Values{"tab": {orgStreamTabPastInstances}}
	if got := orgStreamTab(cfg, orgStreamPagePaths{}, qv); got != "" {
		t.Fatalf("tab=past-instances without hrefs = %q, want Act now", got)
	}
	paths := appOrgStreamPageMode("pv-recovery", "/my/streams/pv-recovery").Paths
	if got := orgStreamTab(cfg, paths, qv); got != orgStreamTabPastInstances {
		t.Fatalf("tab=past-instances = %q", got)
	}
}

func TestOrgStreamBoardTabsHrefsAndSelected(t *testing.T) {
	cfg := streamCfgWithHistory(true)
	base := "/admin/streams/org/feragame/pv-recovery"
	paths := adminOrgStreamPageMode("feragame", "pv-recovery", base).Paths
	labels := []string{"stream_act_now_heading", "stream_history_heading", "stream_board_tab_past_instances"}
	hrefs := []string{base + "/", base + "/?tab=history", base + "/?tab=past-instances"}
	for selected, tab := range []string{"", orgStreamTabHistory, orgStreamTabPastInstances} {
		tabs := orgStreamBoardTabs(cfg, paths, tab)
		if len(tabs) != 3 {
			t.Fatalf("tab %q: tabs = %#v, want three", tab, tabs)
		}
		for i, got := range tabs {
			if got.LabelKey != labels[i] || got.Href != hrefs[i] || got.Selected != (i == selected) {
				t.Fatalf("tab %q: tabs[%d] = %#v", tab, i, got)
			}
		}
	}
	noPast := paths
	noPast.PastInstancesHref = nil
	if got := orgStreamBoardTabs(cfg, noPast, ""); len(got) != 2 {
		t.Fatalf("without Past instances hrefs want Act now and History, got %#v", got)
	}
	if got := orgStreamBoardTabs(streamCfgWithHistory(false), noPast, ""); got != nil {
		t.Fatalf("a stream with only Act now has no tabs, got %#v", got)
	}
	onlyPast := orgStreamBoardTabs(streamCfgWithHistory(false), paths, orgStreamTabPastInstances)
	if len(onlyPast) != 2 || onlyPast[0].LabelKey != "stream_act_now_heading" || !onlyPast[1].Selected {
		t.Fatalf("without History tabs are Act now and Past instances, got %#v", onlyPast)
	}
}

func TestOrgHistoryLegendListsRestLast(t *testing.T) {
	cfg := historyViewCfg(t)
	_, _, legend := orgHistoryRowColumns(cfg, cfg.Stream.History.Show)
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

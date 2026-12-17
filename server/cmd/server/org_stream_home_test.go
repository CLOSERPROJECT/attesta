package main

import (
	"net/url"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func TestAppOrgPresentBoardModeKeepsTaskAndPreview(t *testing.T) {
	m := appOrgPresentBoardMode("pv-recovery", "/my/streams/pv-recovery")
	if m.Observer {
		t.Fatal("app mode must not force observer projection")
	}
	if m.Paths.TaskHref == nil || m.Paths.PreviewHref == nil || m.Paths.DetailHref == nil {
		t.Fatal("app mode must expose detail, task, and preview hrefs")
	}
	if m.Paths.HistoryQueryHref == nil || m.Paths.HistoryBase != "/my/streams/pv-recovery" {
		t.Fatalf("app mode must wire history query paths: %#v", m.Paths)
	}
}

func TestAdminOrgPresentBoardModeCouplesObserverAndReadOnlyPaths(t *testing.T) {
	m := adminOrgPresentBoardMode("feragame", "pv-recovery", "/admin/orgs/feragame/streams/pv-recovery")
	if !m.Observer {
		t.Fatal("admin mode must force observer projection")
	}
	if m.Paths.TaskHref != nil || m.Paths.PreviewHref != nil {
		t.Fatal("admin mode must omit task and preview hrefs")
	}
	if m.Paths.DetailHref == nil {
		t.Fatal("admin mode still needs instance detail hrefs")
	}
	if m.Paths.HistoryQueryHref == nil || m.Paths.HistoryBase != "/admin/orgs/feragame/streams/pv-recovery" {
		t.Fatalf("admin mode must wire history query paths: %#v", m.Paths)
	}
}

func TestMapOrgHistoryViewUsesPresentBoardPathsForLeaf(t *testing.T) {
	cfg := org.OrgConfig{Stream: &org.StreamConfig{History: &org.StreamHistory{
		Views: &org.HistoryViews{
			Rows:   &org.HistoryView{Label: "Lotto"},
			Totals: &org.HistoryView{Label: "Periodo"},
		},
	}}}
	hist := org.History{
		From: "2026-03-11", To: "2026-03-11",
		Cards: []org.HistoryCard{{Key: "L1", Title: "Lot 1", StreamInstanceID: "inst-1"}},
	}
	app := mapOrgHistoryView(cfg, hist, appOrgPresentBoardMode("pv-recovery", "/my/streams/pv-recovery").Paths, "")
	if len(app.Cards) != 1 || app.Cards[0].Href != org.AppOrgInstancePath("pv-recovery", "inst-1") {
		t.Fatalf("app leaf href = %#v", app.Cards)
	}
	withDL := org.History{
		From: "2026-03-11", To: "2026-03-11",
		Cards: []org.HistoryCard{{
			Key: "L1", Title: "Lot 1", StreamInstanceID: "inst-1",
			DigitalLink: "https://example.test/dl/L1",
		}},
	}
	dlView := mapOrgHistoryView(cfg, withDL, appOrgPresentBoardMode("pv-recovery", "/my/streams/pv-recovery").Paths, "")
	if len(dlView.Cards) != 1 || dlView.Cards[0].Href != "https://example.test/dl/L1" {
		t.Fatalf("DigitalLink leaf href = %#v", dlView.Cards)
	}
	if app.QueryBase != "/my/streams/pv-recovery" {
		t.Fatalf("app QueryBase = %q", app.QueryBase)
	}
	admin := mapOrgHistoryView(cfg, hist, adminOrgPresentBoardMode("feragame", "pv-recovery", "/admin/orgs/feragame/streams/pv-recovery").Paths, "")
	wantAdmin := adminOrgStreamInstancePath("feragame", "pv-recovery", "inst-1")
	if len(admin.Cards) != 1 || admin.Cards[0].Href != wantAdmin {
		t.Fatalf("admin leaf href = %#v, want %q", admin.Cards, wantAdmin)
	}
	if admin.QueryBase != "/admin/orgs/feragame/streams/pv-recovery" {
		t.Fatalf("admin QueryBase = %q", admin.QueryBase)
	}
}

func TestMapOrgHistoryViewUsesPresentedDrill(t *testing.T) {
	cfg := org.OrgConfig{Stream: &org.StreamConfig{History: &org.StreamHistory{
		Views: &org.HistoryViews{Rows: &org.HistoryView{Label: "Lotto"}},
	}}}
	hist := org.History{
		From: "2026-03-11", To: "2026-03-12", Drill: "day",
		Cards: []org.HistoryCard{{
			Key: "range", Title: "Period",
			DayBars: []org.HistoryDayBar{{Day: "2026-03-11"}},
		}},
	}
	view := mapOrgHistoryView(cfg, hist, appOrgPresentBoardMode("pv-recovery", "/my/streams/pv-recovery").Paths, "")
	if len(view.Cards) != 1 || !view.Cards[0].LiveSwap {
		t.Fatalf("drill card = %#v", view.Cards)
	}
	wantCard := orgHistoryQueryURL("/my/streams/pv-recovery", "day", "2026-03-11", "2026-03-12")
	if view.Cards[0].Href != wantCard {
		t.Fatalf("range drill href = %q, want %q", view.Cards[0].Href, wantCard)
	}
	wantBar := orgHistoryQueryURL("/my/streams/pv-recovery", "day", "2026-03-11", "2026-03-11")
	if len(view.Cards[0].DayBars) != 1 || view.Cards[0].DayBars[0].Href != wantBar {
		t.Fatalf("day bar href = %#v", view.Cards[0].DayBars)
	}
}

func TestPresentBoardNilDetailHrefOmitsInstanceLinks(t *testing.T) {
	act := mapOrgActNowView("pv-recovery", org.ActNow{
		Cards: []org.ActNowCard{{InstanceID: "inst-1", Label: "Truck"}},
	}, orgPresentBoardPaths{})
	if len(act.Cards) != 1 || act.Cards[0].DetailHref != "" {
		t.Fatalf("nil DetailHref must omit act-now href, got %#v", act.Cards)
	}
	hist := mapOrgHistoryView(org.OrgConfig{}, org.History{
		From: "2026-03-11", To: "2026-03-11",
		Cards: []org.HistoryCard{{Key: "L1", Title: "Lot 1", StreamInstanceID: "inst-1"}},
	}, orgPresentBoardPaths{}, "")
	if len(hist.Cards) != 1 || hist.Cards[0].Href != "" {
		t.Fatalf("nil DetailHref must omit history leaf href, got %#v", hist.Cards)
	}
}

func TestMapOrgHistoryViewOptionsFromConfig(t *testing.T) {
	cfg := org.OrgConfig{Stream: &org.StreamConfig{History: &org.StreamHistory{
		Views: &org.HistoryViews{
			Rows:   &org.HistoryView{Label: "Lotto"},
			Totals: &org.HistoryView{Label: "Periodo"},
		},
	}}}
	hist := org.History{
		From: "2026-03-11", To: "2026-03-12",
		Cards: []org.HistoryCard{{Key: "L1", Title: "Lot 1", StreamInstanceID: "inst-1"}},
	}
	adminBase := "/admin/orgs/feragame/streams/pv-recovery"
	view := mapOrgHistoryView(cfg, hist, adminOrgPresentBoardMode("feragame", "pv-recovery", adminBase).Paths, "")
	if len(view.ViewOptions) != 2 {
		t.Fatalf("view options = %#v", view.ViewOptions)
	}
	if view.ViewOptions[0].Key != "rows" || view.ViewOptions[0].Label != "Lotto" || !view.ViewOptions[0].Selected {
		t.Fatalf("default rows option = %#v", view.ViewOptions[0])
	}
	wantRows := orgHistoryViewQueryURL(adminBase, "rows", "2026-03-11", "2026-03-12")
	if view.ViewOptions[0].Href != wantRows {
		t.Fatalf("rows href = %q, want %q", view.ViewOptions[0].Href, wantRows)
	}
	if view.ViewOptions[1].Key != "totals" || view.ViewOptions[1].Label != "Periodo" || view.ViewOptions[1].Selected {
		t.Fatalf("totals option = %#v", view.ViewOptions[1])
	}
	wantTotals := orgHistoryViewQueryURL(adminBase, "totals", "2026-03-11", "2026-03-12")
	if view.ViewOptions[1].Href != wantTotals {
		t.Fatalf("totals href = %q, want %q", view.ViewOptions[1].Href, wantTotals)
	}
	if strings.Contains(view.ViewOptions[0].Href, "zoom=") || strings.Contains(view.ViewOptions[1].Href, "zoom=") {
		t.Fatalf("view option hrefs must not emit zoom=: %#v", view.ViewOptions)
	}

	totalsSelected := mapOrgHistoryView(cfg, hist, adminOrgPresentBoardMode("feragame", "pv-recovery", adminBase).Paths, "totals")
	if !totalsSelected.ViewOptions[1].Selected || totalsSelected.ViewOptions[0].Selected {
		t.Fatalf("selected totals = %#v", totalsSelected.ViewOptions)
	}

	wantLeaf := adminOrgStreamInstancePath("feragame", "pv-recovery", "inst-1")
	if len(view.Cards) != 1 || view.Cards[0].Href != wantLeaf {
		t.Fatalf("admin leaf href = %#v, want %q", view.Cards, wantLeaf)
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
		if got := orgStreamTab(cfg, qv); got != "" {
			t.Fatalf("orgStreamTab(%q) = %q, want Act now", raw, got)
		}
	}
	if got := orgStreamTab(cfg, url.Values{"tab": {"history"}}); got != orgStreamTabHistory {
		t.Fatalf("tab=history = %q", got)
	}
}

func TestOrgStreamTabHistoryRequiresConfiguredHistory(t *testing.T) {
	for _, cfg := range []org.OrgConfig{streamCfgWithHistory(false), {}} {
		if got := orgStreamTab(cfg, url.Values{"tab": {"history"}}); got != "" {
			t.Fatalf("tab=history without stream.history = %q, want Act now", got)
		}
	}
}

func TestOrgStreamBoardTabsHrefsAndSelected(t *testing.T) {
	cfg := streamCfgWithHistory(true)
	base := "/admin/streams/org/feragame/pv-recovery"
	act := orgStreamBoardTabs(cfg, base, "")
	if len(act) != 2 ||
		act[0].LabelKey != "stream_act_now_heading" || act[0].Href != base+"/" || !act[0].Selected ||
		act[1].LabelKey != "stream_history_heading" || act[1].Href != base+"/?tab=history" || act[1].Selected {
		t.Fatalf("Act now tabs = %#v", act)
	}
	hist := orgStreamBoardTabs(cfg, base+"/", orgStreamTabHistory)
	if hist[0].Selected || !hist[1].Selected || hist[0].Href != base+"/" {
		t.Fatalf("History tabs = %#v", hist)
	}
	if got := orgStreamBoardTabs(streamCfgWithHistory(false), base, ""); got != nil {
		t.Fatalf("a stream without History has no tabs, got %#v", got)
	}
}

func TestOrgHistoryQueryURLAlwaysCarriesTab(t *testing.T) {
	base := "/my/streams/pv-recovery"
	for name, got := range map[string]string{
		"view": orgHistoryViewQueryURL(base, "totals", "2026-11-01", "2026-11-02"),
		"zoom": orgHistoryQueryURL(base, "day", "", ""),
		"bare": orgHistoryViewQueryURL(base, "", "", ""),
	} {
		if !strings.Contains(got, "tab=history") {
			t.Fatalf("%s href %q must carry tab=history", name, got)
		}
	}
	if got, want := orgHistoryViewQueryURL(base, "totals", "2026-11-01", "2026-11-02"), base+"/?from=2026-11-01&tab=history&to=2026-11-02&view=totals"; got != want {
		t.Fatalf("view href = %q, want %q", got, want)
	}
}

package main

import (
	"net/url"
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

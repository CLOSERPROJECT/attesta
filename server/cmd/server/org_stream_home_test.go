package main

import (
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func TestAppOrgPresentBoardModeKeepsTaskAndPreview(t *testing.T) {
	m := appOrgPresentBoardMode("pv-recovery")
	if m.Observer {
		t.Fatal("app mode must not force observer projection")
	}
	if m.Paths.TaskHref == nil || m.Paths.PreviewHref == nil || m.Paths.DetailHref == nil {
		t.Fatal("app mode must expose detail, task, and preview hrefs")
	}
}

func TestAdminOrgPresentBoardModeCouplesObserverAndReadOnlyPaths(t *testing.T) {
	m := adminOrgPresentBoardMode("feragame", "pv-recovery")
	if !m.Observer {
		t.Fatal("admin mode must force observer projection")
	}
	if m.Paths.TaskHref != nil || m.Paths.PreviewHref != nil {
		t.Fatal("admin mode must omit task and preview hrefs")
	}
	if m.Paths.DetailHref == nil {
		t.Fatal("admin mode still needs instance detail hrefs")
	}
}

func TestMapOrgHistoryViewUsesPresentBoardPathsForLeaf(t *testing.T) {
	cfg := org.OrgConfig{Stream: &org.StreamConfig{History: &org.StreamHistory{
		Zoom: []org.HistoryZoom{{Key: "lot", By: org.HistoryZoomByEntity}},
	}}}
	hist := org.History{
		Zoom: "lot", From: "2026-03-11", To: "2026-03-11",
		Cards: []org.HistoryCard{{Key: "L1", Title: "Lot 1", StreamInstanceID: "inst-1"}},
	}
	app := mapOrgHistoryView(cfg, "pv-recovery", "/my/streams/pv-recovery", hist, appOrgPresentBoardMode("pv-recovery").Paths)
	if len(app.Cards) != 1 || app.Cards[0].Href != org.AppOrgInstancePath("pv-recovery", "inst-1") {
		t.Fatalf("app leaf href = %#v", app.Cards)
	}
	admin := mapOrgHistoryView(cfg, "pv-recovery", "/admin/orgs/feragame/streams/pv-recovery", hist, adminOrgPresentBoardMode("feragame", "pv-recovery").Paths)
	wantAdmin := adminOrgStreamInstancePath("feragame", "pv-recovery", "inst-1")
	if len(admin.Cards) != 1 || admin.Cards[0].Href != wantAdmin {
		t.Fatalf("admin leaf href = %#v, want %q", admin.Cards, wantAdmin)
	}
}

func TestMapOrgHistoryViewUsesPresentedDrill(t *testing.T) {
	cfg := org.OrgConfig{Stream: &org.StreamConfig{History: &org.StreamHistory{
		Zoom: []org.HistoryZoom{
			{Key: "range", By: org.HistoryZoomByRange, Drill: "day"},
			{Key: "day", By: org.HistoryZoomByDay, Drill: "truck"},
		},
	}}}
	hist := org.History{
		Zoom: "range", From: "2026-03-11", To: "2026-03-12", Drill: "day",
		Cards: []org.HistoryCard{{
			Key: "range", Title: "Period",
			DayBars: []org.HistoryDayBar{{Day: "2026-03-11"}},
		}},
	}
	view := mapOrgHistoryView(cfg, "pv-recovery", "/my/streams/pv-recovery", hist, appOrgPresentBoardMode("pv-recovery").Paths)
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

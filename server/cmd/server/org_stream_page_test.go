package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
)

type countingPastInstancesStore struct {
	org.DomainStore
	opens int
	lists int
}

func (s *countingPastInstancesStore) GetOpen(ctx context.Context, scope org.Scope) (org.Domain, error) {
	s.opens++
	return s.DomainStore.GetOpen(ctx, scope)
}

func (s *countingPastInstancesStore) ListClosedJobInstances(ctx context.Context, scope org.Scope, jobID string, offset, limit int) ([]org.JobInstance, int, error) {
	s.lists++
	return s.DomainStore.ListClosedJobInstances(ctx, scope, jobID, offset, limit)
}

func TestOrgStreamPageModesWirePastInstancesTab(t *testing.T) {
	app := appOrgStreamPageMode("pv-recovery", "/my/streams/pv-recovery").Paths
	admin := adminOrgStreamPageMode("feragame", "pv-recovery", "/admin/streams/org/feragame/pv-recovery").Paths
	for _, tc := range []struct {
		name  string
		paths orgStreamPagePaths
		base  string
	}{
		{"app", app, "/my/streams/pv-recovery/"},
		{"admin", admin, "/admin/streams/org/feragame/pv-recovery/"},
	} {
		if tc.paths.ActNowHref != tc.base {
			t.Fatalf("%s ActNowHref = %q, want %q", tc.name, tc.paths.ActNowHref, tc.base)
		}
		if tc.paths.PastInstancesHref == nil {
			t.Fatalf("%s mode must wire PastInstancesHref", tc.name)
		}
		if got, want := tc.paths.PastInstancesHref(1), tc.base+"?tab=past-instances"; got != want {
			t.Fatalf("%s page 1 = %q, want %q", tc.name, got, want)
		}
		if got, want := tc.paths.PastInstancesHref(3), tc.base+"?page=3&tab=past-instances"; got != want {
			t.Fatalf("%s page 3 = %q, want %q", tc.name, got, want)
		}
	}
}

func myOrgStreamHomeView(t *testing.T, server *Server, rawQuery string) HomeView {
	t.Helper()
	scope := org.FeragameScope()
	orgCfg, err := server.stagePages().loadOrgActiveConfig(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	cfg := runtimeConfigFromOrgStream(orgCfg, scope.Org)
	user := &access.User{Email: "op@example.com", OrgSlug: scope.Org, RoleSlugs: []string{"administration"}}
	target := streamPath(scope.Stream) + "/"
	if rawQuery != "" {
		target += "?" + rawQuery
	}
	req := httptest.NewRequest(http.MethodGet, target, nil)
	return server.stagePages().buildOrgWorkflowHomeView(t.Context(), req, user, scope.Stream, cfg, nil)
}

func TestOrgStreamPageDefaultTabSkipsPastInstances(t *testing.T) {
	server := newAdminOrgStreamServerAligned(t)
	counted := &countingPastInstancesStore{DomainStore: server.orgDomains}
	server.orgDomains = counted

	view := myOrgStreamHomeView(t, server, "")
	if counted.lists != 0 {
		t.Fatalf("default tab listed past instances %d times, want 0", counted.lists)
	}
	if view.Org.PastInstances != nil {
		t.Fatalf("default tab PastInstances = %#v, want nil", view.Org.PastInstances)
	}
	if view.Org.ActNow == nil || len(view.Org.ActNow.Groups) == 0 {
		t.Fatalf("default tab must present Act now: %#v", view.Org.ActNow)
	}
	if len(view.Org.Tabs) != 3 || !view.Org.Tabs[0].Selected || view.Org.Tabs[1].Selected || view.Org.Tabs[2].Selected {
		t.Fatalf("tabs = %#v, want Act now selected", view.Org.Tabs)
	}
}

func TestOrgStreamPagePastInstancesTabSkipsActNowAndHistory(t *testing.T) {
	server := newAdminOrgStreamServerAligned(t)
	putPastInstances(t, server, 2)
	counted := &countingPastInstancesStore{DomainStore: server.orgDomains}
	server.orgDomains = counted

	view := myOrgStreamHomeView(t, server, "tab=past-instances")
	if counted.lists == 0 {
		t.Fatal("Past instances tab must list instances")
	}
	if counted.opens != 0 {
		t.Fatalf("Past instances tab loaded the Open Domain %d times, want 0", counted.opens)
	}
	if view.Org.ActNow != nil || view.Org.History != nil {
		t.Fatalf("Past instances tab must not present Act now or History: act now %#v history %#v", view.Org.ActNow, view.Org.History)
	}
	if view.Org.PastInstances == nil {
		t.Fatal("Past instances tab must set PastInstances")
	}
	ids := map[string]bool{}
	for _, row := range view.Org.PastInstances.Rows {
		ids[row.InstanceID] = true
		if row.ClosedAtISO == "" {
			t.Fatalf("Past instances must list closed rows with ClosedAt, got %#v", row)
		}
	}
	if !ids["T-01"] || !ids["T-02"] || ids["T-open"] {
		t.Fatalf("rows = %#v, want closed T-01/T-02 and no open T-open", view.Org.PastInstances.Rows)
	}
	if len(view.Org.Tabs) != 3 || !view.Org.Tabs[2].Selected || view.Org.Tabs[0].Selected || view.Org.Tabs[1].Selected {
		t.Fatalf("tabs = %#v, want past instances selected", view.Org.Tabs)
	}
}

// putPastInstances replaces the stream Domain with n closed anchor instances,
// oldest first, plus one open instance that must stay off the Past instances list.
func putPastInstances(t *testing.T, server *Server, n int) {
	t.Helper()
	closedAt := time.Date(2026, 11, 1, 17, 30, 0, 0, time.UTC)
	domain := org.EmptyDomain()
	for i := 1; i <= n; i++ {
		inst := org.JobInstance{
			JobID: "intake", ID: fmt.Sprintf("T-%02d", i), Label: fmt.Sprintf("Truck %02d", i),
			Closing: org.Closing{Instance: fmt.Sprintf("T-%02d", i), At: closedAt.Add(time.Duration(i) * time.Minute)},
		}
		domain.JobInstances = append(domain.JobInstances, inst)
	}
	domain.JobInstances = append(domain.JobInstances, org.JobInstance{
		JobID: "intake", ID: "T-open", Label: "Truck open",
	})
	if err := server.orgDomains.Put(t.Context(), org.FeragameScope(), domain); err != nil {
		t.Fatal(err)
	}
}

func TestAdminOrgStreamPastInstancesPaginatesAndShowsClosed(t *testing.T) {
	server := newAdminOrgStreamServerAligned(t)
	putPastInstances(t, server, orgPastInstancesPageSize+2)
	base := "/admin/streams/org/feragame/pv-recovery/"

	req := httptest.NewRequest(http.MethodGet, base+"?tab=past-instances&page=2", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="stream-past-instances"`,
		`href="` + adminOrgStreamInstancePath("feragame", "pv-recovery", "T-01") + `"`,
		"T-02",
		`class="stream-act-now-card-name">`,
		`data-stream-status="done">` + testCatalogT(t, "stream_past_instances_closed"),
		`datetime="2026-11-01T17:31:00Z"`,
		`hx-target="#stream-past-instances"`,
		`hx-push-url="true"`,
		`href="` + base + `?tab=past-instances"`,
		`aria-label="` + testCatalogT(t, "stream_past_instances_pagination") + `"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("page 2 missing %q, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, "T-03") || strings.Contains(body, "T-open") {
		t.Fatalf("page 2 must hold only the two oldest closed instances, got:\n%s", body)
	}
	if strings.Contains(body, "list-row") {
		t.Fatalf("Past instances rows must use Act now card markup, got:\n%s", body)
	}
	if !strings.Contains(body, ">Truck 01<") {
		t.Fatalf("a label that differs from the id must show, got:\n%s", body)
	}
	if date, chip := strings.Index(body, `datetime="2026-11-01T17:32:00Z"`), strings.Index(body, `data-stream-status="done">`+testCatalogT(t, "stream_past_instances_closed")); date < 0 || chip < date {
		t.Fatalf("date must come before the status chip (date %d, chip %d)", date, chip)
	}
	if strings.Contains(body, `id="stream-act-now"`) || strings.Contains(body, `id="stream-history"`) {
		t.Fatalf("Past instances tab must not render Act now / History, got:\n%s", body)
	}

	req = httptest.NewRequest(http.MethodGet, base, nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec = httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	body = rec.Body.String()
	if strings.Contains(body, `id="stream-past-instances"`) {
		t.Fatalf("default tab must not render Past instances, got:\n%s", body)
	}
	if !strings.Contains(body, `hx-get="`+base+`?tab=past-instances"`) {
		t.Fatalf("default tab must link the Past instances tab, got:\n%s", body)
	}
}

func TestMapOrgPastInstancesViewHidesLabelThatRepeatsID(t *testing.T) {
	past := org.PastInstances{Noun: "Camion", Page: 1, TotalPages: 1, Rows: []org.PastInstance{
		{ID: "T-01", Label: " T-01 "},
		{ID: "T-02", Label: "Truck 02"},
		{ID: "T-03"},
	}}
	view := mapOrgPastInstancesView(past, orgStreamPagePaths{PastInstancesHref: func(int) string { return "/" }})
	if view.Noun != "Camion" {
		t.Fatalf("Noun = %q", view.Noun)
	}
	got := []string{view.Rows[0].Label, view.Rows[1].Label, view.Rows[2].Label}
	if got[0] != "" || got[1] != "Truck 02" || got[2] != "" {
		t.Fatalf("labels = %q", got)
	}
}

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
		if got := orgStreamTab(cfg, orgStreamPagePaths{}, qv); got != orgStreamTabActNow {
			t.Fatalf("orgStreamTab(%q) = %q, want Act now", raw, got)
		}
	}
	if got := orgStreamTab(cfg, orgStreamPagePaths{}, url.Values{"tab": {"history"}}); got != orgStreamTabHistory {
		t.Fatalf("tab=history = %q", got)
	}
}

func TestOrgStreamTabHistoryRequiresConfiguredHistory(t *testing.T) {
	for _, cfg := range []org.OrgConfig{streamCfgWithHistory(false), {}} {
		if got := orgStreamTab(cfg, orgStreamPagePaths{}, url.Values{"tab": {"history"}}); got != orgStreamTabActNow {
			t.Fatalf("tab=history without stream.history = %q, want Act now", got)
		}
	}
}

func TestOrgStreamTabPastInstancesRequiresHrefs(t *testing.T) {
	cfg := streamCfgWithHistory(true)
	qv := url.Values{"tab": {orgStreamTabPastInstances}}
	if got := orgStreamTab(cfg, orgStreamPagePaths{}, qv); got != orgStreamTabActNow {
		t.Fatalf("tab=past-instances without hrefs = %q, want Act now", got)
	}
	paths := appOrgStreamPageMode("pv-recovery", "/my/streams/pv-recovery").Paths
	if got := orgStreamTab(cfg, paths, qv); got != orgStreamTabPastInstances {
		t.Fatalf("tab=past-instances = %q", got)
	}
}

func TestOrgStreamPageTabsHrefsAndSelected(t *testing.T) {
	cfg := streamCfgWithHistory(true)
	base := "/admin/streams/org/feragame/pv-recovery"
	paths := adminOrgStreamPageMode("feragame", "pv-recovery", base).Paths
	labels := []string{"stream_act_now_heading", "stream_history_heading", "stream_board_tab_past_instances"}
	hrefs := []string{base + "/", base + "/?tab=history", base + "/?tab=past-instances"}
	for selected, tab := range []string{orgStreamTabActNow, orgStreamTabHistory, orgStreamTabPastInstances} {
		tabs := orgStreamPageTabs(cfg, paths, tab)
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
	if got := orgStreamPageTabs(cfg, noPast, orgStreamTabActNow); len(got) != 2 {
		t.Fatalf("without Past instances hrefs want Act now and History, got %#v", got)
	}
	if got := orgStreamPageTabs(streamCfgWithHistory(false), noPast, orgStreamTabActNow); got != nil {
		t.Fatalf("a stream with only Act now has no tabs, got %#v", got)
	}
	onlyPast := orgStreamPageTabs(streamCfgWithHistory(false), paths, orgStreamTabPastInstances)
	if len(onlyPast) != 2 || onlyPast[0].LabelKey != "stream_act_now_heading" || !onlyPast[1].Selected {
		t.Fatalf("without History tabs are Act now and Past instances, got %#v", onlyPast)
	}
}

func TestPresentOrgStreamPageSetsOnlySelectedBody(t *testing.T) {
	server := newAdminOrgStreamServerAligned(t)
	scope := org.FeragameScope()
	orgCfg, err := server.stagePages().loadOrgActiveConfig(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	mode := appOrgStreamPageMode(scope.Stream, streamPath(scope.Stream))
	for _, tc := range []struct {
		raw  string
		tab  string
		live bool
	}{
		{"", orgStreamTabActNow, true},
		{"tab=history", orgStreamTabHistory, false},
		{"tab=past-instances", orgStreamTabPastInstances, true},
		{"tab=bogus", orgStreamTabActNow, true},
	} {
		qv, err := url.ParseQuery(tc.raw)
		if err != nil {
			t.Fatal(err)
		}
		page, err := server.stagePages().presentOrgStreamPage(t.Context(), orgCfg, scope, []string{"administration"}, mode, qv, "en")
		if err != nil {
			t.Fatalf("%q: %v", tc.raw, err)
		}
		if page.Tab != tc.tab || page.LiveRefresh != tc.live {
			t.Fatalf("%q: Tab %q LiveRefresh %v, want %q %v", tc.raw, page.Tab, page.LiveRefresh, tc.tab, tc.live)
		}
		set := map[string]bool{
			orgStreamTabActNow:        page.ActNow != nil,
			orgStreamTabHistory:       page.History != nil,
			orgStreamTabPastInstances: page.PastInstances != nil,
		}
		for tab, isSet := range set {
			if isSet != (tab == tc.tab) {
				t.Fatalf("%q: body %q set = %v, want only %q", tc.raw, tab, isSet, tc.tab)
			}
		}
	}
}

func TestOrgStreamPageTemplateDispatchesOnTab(t *testing.T) {
	tmpl := parseTestTemplates(t)
	render := func(view HomeView) string {
		t.Helper()
		var out strings.Builder
		if err := tmpl.ExecuteTemplate(&out, "stream_dashboard_results", view); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	stray := render(HomeView{Org: OrgStreamPageView{
		Tab:     orgStreamTabHistory,
		History: &StreamHistoryView{HeadingKey: "stream_history_heading", EmptyKey: "stream_history_empty"},
		ActNow:  &StreamActNowView{EmptyKey: "stream_act_now_empty"},
	}})
	if !strings.Contains(stray, `id="stream-history"`) || strings.Contains(stray, `id="stream-act-now"`) || strings.Contains(stray, `id="stream-past-instances"`) {
		t.Fatalf("history tab must render only the history panel:\n%s", stray)
	}
	if !strings.Contains(stray, "stream-present-board") {
		t.Fatal("Org page must carry stream-present-board")
	}
}

func TestAdminOrgStreamPastInstancesShowsWorkEndedEarly(t *testing.T) {
	server := newAdminOrgStreamServerAligned(t)
	closedAt := time.Date(2026, 11, 1, 17, 30, 0, 0, time.UTC)
	domain := org.EmptyDomain()
	domain.JobInstances = append(domain.JobInstances, org.JobInstance{
		JobID: "intake", ID: "T-01", Label: "T-01",
		Closing: org.Closing{Instance: "T-01", At: closedAt},
		Outcome: org.Outcome{Key: "rejected", Reason: "wet\ncardboard", UserName: "Olga B."},
	})
	if err := server.orgDomains.Put(t.Context(), org.FeragameScope(), domain); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/pv-recovery/?tab=past-instances", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	body := rec.Body.String()
	for _, want := range []string{
		`data-stream-status="ended">rejected<`,
		">wet\ncardboard<",
		testCatalogT(t, "ended_by", "name", "Olga B."),
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page missing %q", want)
		}
	}
	if strings.Contains(body, ">"+testCatalogT(t, "stream_past_instances_closed")+"<") || strings.Contains(body, `data-stream-status="done"`) {
		t.Error("an ended instance must not look finished")
	}
	if t.Failed() {
		t.Log(body)
	}
}

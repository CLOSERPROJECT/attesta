package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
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
	app := memberMode(org.FeragameScope()).Paths
	admin := readOnlyMode(org.FeragameScope()).Paths
	for _, tc := range []struct {
		name  string
		paths stagePaths
		base  string
	}{
		{"app", app, "/my/streams/pv-recovery/"},
		{"admin", admin, "/admin/streams/org/feragame/pv-recovery/"},
	} {
		if got := tc.paths.Stage + "/"; got != tc.base {
			t.Fatalf("%s Stage = %q, want %q", tc.name, got, tc.base)
		}
		if got, want := tc.paths.PastInstances(1), tc.base+"?tab=past-instances"; got != want {
			t.Fatalf("%s page 1 = %q, want %q", tc.name, got, want)
		}
		if got, want := tc.paths.PastInstances(3), tc.base+"?page=3&tab=past-instances"; got != want {
			t.Fatalf("%s page 3 = %q, want %q", tc.name, got, want)
		}
	}
}

func myOrgStreamHomeView(t *testing.T, server *stagesTestArea, rawQuery string) stageView {
	t.Helper()
	scope := org.FeragameScope()
	stage, err := server.pages().load(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	user := &access.User{Email: "op@example.com", OrgSlug: scope.Org, RoleSlugs: []string{"administration"}}
	target := stagePath(scope.Stream) + "/"
	if rawQuery != "" {
		target += "?" + rawQuery
	}
	req := httptest.NewRequest(http.MethodGet, target, nil)
	return server.pages().stageView(req, user, stage, memberMode(scope), stageBreadcrumbs(stage))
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
func putPastInstances(t *testing.T, server *stagesTestArea, n int) {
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
	putPastInstances(t, server, 12)
	base := "/admin/streams/org/feragame/pv-recovery/"

	req := httptest.NewRequest(http.MethodGet, base+"?tab=past-instances&page=2", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="stream-past-instances"`,
		`href="` + readOnlyInstancePath(org.FeragameScope(), "T-01") + `"`,
		"T-02",
		`class="stream-act-now-card-name">`,
		`data-stream-status="done">` + stageText(t, "stream_past_instances_closed"),
		`datetime="2026-11-01T17:31:00Z"`,
		`hx-target="#stream-past-instances"`,
		`hx-push-url="true"`,
		`href="` + base + `?tab=past-instances"`,
		`aria-label="` + stageText(t, "stream_past_instances_pagination") + `"`,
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
	if date, chip := strings.Index(body, `datetime="2026-11-01T17:32:00Z"`), strings.Index(body, `data-stream-status="done">`+stageText(t, "stream_past_instances_closed")); date < 0 || chip < date {
		t.Fatalf("date must come before the status chip (date %d, chip %d)", date, chip)
	}
	if strings.Contains(body, `id="stream-act-now"`) || strings.Contains(body, `id="stream-history"`) {
		t.Fatalf("Past instances tab must not render Act now / History, got:\n%s", body)
	}

	req = httptest.NewRequest(http.MethodGet, base, nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec = httptest.NewRecorder()
	server.ServeHTTP(rec, req)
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
	view := mapPastInstances(past, memberMode(org.FeragameScope()).Paths)
	if view.Noun != "Camion" {
		t.Fatalf("Noun = %q", view.Noun)
	}
	got := []string{view.Rows[0].Label, view.Rows[1].Label, view.Rows[2].Label}
	if got[0] != "" || got[1] != "Truck 02" || got[2] != "" {
		t.Fatalf("labels = %q", got)
	}
}

func TestAppOrgStreamPageModeKeepsDetailAndPreview(t *testing.T) {
	m := memberMode(org.FeragameScope())
	if m.Observer {
		t.Fatal("app mode must not force observer projection")
	}
	if m.Paths.Preview == "" || m.Paths.Instance == nil {
		t.Fatal("app mode must expose detail and preview hrefs")
	}
	if m.Paths.Stage != "/my/streams/pv-recovery" {
		t.Fatalf("app mode must wire history query paths: %#v", m.Paths)
	}
}

func TestAdminOrgStreamPageModeCouplesObserverAndReadOnlyPaths(t *testing.T) {
	m := readOnlyMode(org.FeragameScope())
	if !m.Observer {
		t.Fatal("admin mode must force observer projection")
	}
	if m.Paths.Preview != "" {
		t.Fatal("admin mode must omit the preview href")
	}
	if m.Paths.Instance == nil {
		t.Fatal("admin mode still needs instance detail hrefs")
	}
	if m.Paths.Stage != "/admin/streams/org/feragame/pv-recovery" {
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
		if got := chosenTab(cfg, qv); got != tabActNow {
			t.Fatalf("orgStreamTab(%q) = %q, want Act now", raw, got)
		}
	}
	if got := chosenTab(cfg, url.Values{"tab": {"history"}}); got != tabHistory {
		t.Fatalf("tab=history = %q", got)
	}
}

func TestOrgStreamTabHistoryRequiresConfiguredHistory(t *testing.T) {
	for _, cfg := range []org.OrgConfig{streamCfgWithHistory(false)} {
		if got := chosenTab(cfg, url.Values{"tab": {"history"}}); got != tabActNow {
			t.Fatalf("tab=history without stream.history = %q, want Act now", got)
		}
	}
}

func TestOrgStreamPageTabsHrefsAndSelected(t *testing.T) {
	cfg := streamCfgWithHistory(true)
	base := "/admin/streams/org/feragame/pv-recovery"
	paths := readOnlyMode(org.FeragameScope()).Paths
	labels := []string{"stream_act_now_heading", "stream_history_heading", "stream_board_tab_past_instances"}
	hrefs := []string{base + "/", base + "/?tab=history", base + "/?tab=past-instances"}
	for selected, tab := range []string{tabActNow, tabHistory, tabPastInstances} {
		tabs := tabLinks(cfg, paths, tab)
		if len(tabs) != 3 {
			t.Fatalf("tab %q: tabs = %#v, want three", tab, tabs)
		}
		for i, got := range tabs {
			if got.LabelKey != labels[i] || got.Href != hrefs[i] || got.Selected != (i == selected) {
				t.Fatalf("tab %q: tabs[%d] = %#v", tab, i, got)
			}
		}
	}
	onlyPast := tabLinks(streamCfgWithHistory(false), paths, tabPastInstances)
	if len(onlyPast) != 2 || onlyPast[0].LabelKey != "stream_act_now_heading" || !onlyPast[1].Selected {
		t.Fatalf("without History tabs are Act now and Past instances, got %#v", onlyPast)
	}
}

func TestPresentOrgStreamPageSetsOnlySelectedBody(t *testing.T) {
	server := newAdminOrgStreamServerAligned(t)
	scope := org.FeragameScope()
	stage, err := server.pages().load(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	mode := memberMode(scope)
	for _, tc := range []struct {
		raw  string
		tab  string
		live bool
	}{
		{"", tabActNow, true},
		{"tab=history", tabHistory, false},
		{"tab=past-instances", tabPastInstances, true},
		{"tab=bogus", tabActNow, true},
	} {
		qv, err := url.ParseQuery(tc.raw)
		if err != nil {
			t.Fatal(err)
		}
		page, err := server.pages().presentTab(t.Context(), stage, []string{"administration"}, mode, qv, "en")
		if err != nil {
			t.Fatalf("%q: %v", tc.raw, err)
		}
		if page.Tab != tc.tab || page.LiveRefresh != tc.live {
			t.Fatalf("%q: Tab %q LiveRefresh %v, want %q %v", tc.raw, page.Tab, page.LiveRefresh, tc.tab, tc.live)
		}
		set := map[string]bool{
			tabActNow:        page.ActNow != nil,
			tabHistory:       page.History != nil,
			tabPastInstances: page.PastInstances != nil,
		}
		for tab, isSet := range set {
			if isSet != (tab == tc.tab) {
				t.Fatalf("%q: body %q set = %v, want only %q", tc.raw, tab, isSet, tc.tab)
			}
		}
	}
}

func TestOrgStreamPageTemplateDispatchesOnTab(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	render := func(view stageView) string {
		t.Helper()
		var out strings.Builder
		if err := tmpl.ExecuteTemplate(&out, "stream_dashboard_results", view); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	stray := render(stageView{Org: tabView{
		Tab:     tabHistory,
		History: &historyView{HeadingKey: "stream_history_heading", EmptyKey: "stream_history_empty"},
		ActNow:  &actNowView{EmptyKey: "stream_act_now_empty"},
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
	server.ServeHTTP(rec, req)
	body := rec.Body.String()
	for _, want := range []string{
		`data-stream-status="ended">rejected<`,
		">wet\ncardboard<",
		stageText(t, "ended_by", "name", "Olga B."),
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page missing %q", want)
		}
	}
	if strings.Contains(body, ">"+stageText(t, "stream_past_instances_closed")+"<") || strings.Contains(body, `data-stream-status="done"`) {
		t.Error("an ended instance must not look finished")
	}
	if t.Failed() {
		t.Log(body)
	}
}

type activeErrConfigStore struct {
	org.ConfigStore
	err error
}

func (s activeErrConfigStore) ActiveVersion(context.Context, org.Scope) (string, error) {
	return "", s.err
}

func TestStagePagesTellAStoreFailureFromAMissingStage(t *testing.T) {
	cases := []struct {
		err  error
		code int
	}{
		{org.ErrNotFound, http.StatusNotFound},
		{errors.New("config store down"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		member := newMemberArea(t)
		member.orgConfigs = activeErrConfigStore{ConfigStore: member.orgConfigs, err: tc.err}
		for _, path := range []string{
			"/my/streams/pv-recovery/",
			"/my/streams/pv-recovery/instance/start",
			"/my/streams/pv-recovery/instance/x",
		} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: memberAdminSession})
			rec := httptest.NewRecorder()
			member.ServeHTTP(rec, req)
			if rec.Code != tc.code {
				t.Errorf("GET %s with %v = %d, want %d", path, tc.err, rec.Code, tc.code)
			}
		}

		admin := newAdminOrgStreamServerAligned(t)
		admin.orgConfigs = activeErrConfigStore{ConfigStore: admin.orgConfigs, err: tc.err}
		for _, path := range []string{
			"/admin/streams/org/feragame/pv-recovery/",
			"/admin/streams/org/feragame/pv-recovery/x",
		} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
			rec := httptest.NewRecorder()
			admin.ServeHTTP(rec, req)
			if rec.Code != tc.code {
				t.Errorf("GET %s with %v = %d, want %d", path, tc.err, rec.Code, tc.code)
			}
		}
	}
}

func TestStartStreamInstanceTemplatePostsToTheStartAddress(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	for name, tc := range map[string]struct {
		cardTrigger bool
		wantClass   string
	}{
		"card":   {cardTrigger: true, wantClass: `class="btn btn-primary btn-lg stage-card-start"`},
		"header": {cardTrigger: false, wantClass: `class="btn btn-primary"`},
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			view := startInstanceView{StartAction: "/my/streams/wf-a/instance/start", CardTrigger: tc.cardTrigger}
			if err := tmpl.ExecuteTemplate(&out, "start_stream_instance", view); err != nil {
				t.Fatalf("render: %v", err)
			}
			body := out.String()
			for _, want := range []string{
				tc.wantClass,
				`method="post"`,
				`action="/my/streams/wf-a/instance/start"`,
				`type="submit"`,
				stageText(t, "stream_chrome_start"),
			} {
				if !strings.Contains(body, want) {
					t.Fatalf("missing %q in %s", want, body)
				}
			}
		})
	}
}

func TestProcessPageHeaderRendersBreadcrumbs(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	view := instanceView{
		Base: page.Base{
			Body:         "process_body",
			WorkflowName: "Alpha Stream",
		},
		ProcessID:    "abc123",
		InstanceName: "Batch 1",
		Breadcrumbs:  readOnlyInstanceBreadcrumbs(titledStage("alpha", "Alpha Stream"), "abc123", "Batch 1"),
	}
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "process_body", view); err != nil {
		t.Fatalf("render process_body: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="breadcrumbs"`,
		">" + stageTextInHTML(t, "chrome_dashboard") + "<",
		">" + html.EscapeString(stageText(t, "stream_breadcrumb_stream", "name", "Alpha Stream")) + "<",
		html.EscapeString(stageText(t, "stream_breadcrumb_instance", "name", "Batch 1")),
		`href="/admin/streams/org/acme/alpha/abc123/"`,
		`aria-current="page"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in process header, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, "page-header-back") || strings.Contains(body, ">Back<") {
		t.Fatalf("expected Back link removed, got:\n%s", body)
	}
}

func TestStageRowsWhileTheConfigStoreIsDown(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	server := newMemberArea(t)
	server.orgConfigs = brokenStageConfigs{ConfigStore: server.orgConfigs, stream: "pv-recovery"}
	for session, want := range map[string]struct {
		status int
		body   string
	}{
		memberLineSession:                 {http.StatusInternalServerError, "failed to load stream\n"},
		accesstest.PlatformAdminSession(): {http.StatusNotFound, "404 page not found\n"},
	} {
		for _, request := range []string{
			"GET /my/streams/pv-recovery",
			"GET /my/streams/pv-recovery/instance/start",
			"POST /my/streams/pv-recovery/instance/start",
			"GET /my/streams/pv-recovery/instance/x",
			"GET /my/streams/pv-recovery/nope",
		} {
			method, address, _ := strings.Cut(request, " ")
			req := httptest.NewRequest(method, address, nil)
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
			rec := httptest.NewRecorder()
			server.ServeHTTP(rec, req)
			if rec.Code != want.status || rec.Body.String() != want.body {
				t.Errorf("%s: %d %q, want %d %q", request, rec.Code, rec.Body.String(), want.status, want.body)
			}
		}
	}
}

func TestOpenInstanceWhileTheDomainStoreIsDown(t *testing.T) {
	server := newMemberArea(t)
	open := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/my/streams/pv-recovery/instance/missing", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: memberLineSession})
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		return rec
	}
	if rec := open(); rec.Code != http.StatusNotFound || rec.Body.String() != "process not found\n" {
		t.Fatalf("missing instance: %d %q", rec.Code, rec.Body.String())
	}

	server.orgDomains = brokenStageDomains{DomainStore: server.orgDomains, stream: "pv-recovery"}
	logs := captureStageLog(t)
	if rec := open(); rec.Code != http.StatusInternalServerError || rec.Body.String() != "failed to load stream\n" {
		t.Fatalf("store down: %d %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(logs.String(), "domain store down") {
		t.Fatalf("the store error is not logged:\n%s", logs)
	}
}

func titledStage(key, title string) Stage {
	return Stage{Org: "acme", Key: key, Config: org.OrgConfig{Stream: &org.StreamConfig{Title: title}}}
}

func TestStageBreadcrumbs(t *testing.T) {
	got := stageBreadcrumbs(titledStage("wf-a", "Alpha Stream"))
	if len(got) != 2 {
		t.Fatalf("len(Items) = %d, want 2", len(got))
	}
	if got[0].Label.Key != "chrome_dashboard" || got[0].Href != page.HomePath {
		t.Fatalf("root = %+v", got[0])
	}
	if got[1].Label.Key != "stream_breadcrumb_stream" || got[1].Label.Args[1] != "Alpha Stream" || got[1].Href != stagePath("wf-a") || !got[1].Current {
		t.Fatalf("current = %+v", got[1])
	}
}

func TestStageBreadcrumbsFallBackToKey(t *testing.T) {
	got := stageBreadcrumbs(titledStage("wf-a", "  "))
	if got[1].Label.Args[1] != "wf-a" {
		t.Fatalf("label = %q, want the key", got[1].Label.Args[1])
	}
}

func TestReadOnlyBreadcrumbsStage(t *testing.T) {
	streamHref := strings.TrimSuffix(readOnlyStagePath(org.Scope{Org: "acme", Stream: "wf-a"}), "/")
	got := readOnlyBreadcrumbs(titledStage("wf-a", "Alpha Stream"))
	if len(got) != 4 {
		t.Fatalf("len(Items) = %d, want 4", len(got))
	}
	if got[0].Label.Key != "chrome_dashboard" || got[0].Href != page.HomePath {
		t.Fatalf("root = %+v", got[0])
	}
	if got[1].Label.Key != "chrome_breadcrumb_platform_admin" || got[1].Href != page.AdminPath("") {
		t.Fatalf("platform = %+v", got[1])
	}
	if got[2].Label.Key != "admin_console_nav_stages" || got[2].Href != page.AdminPath("stages") {
		t.Fatalf("stages = %+v", got[2])
	}
	if got[3].Label.Key != "stream_breadcrumb_stream" || got[3].Label.Args[1] != "Alpha Stream" || got[3].Href != streamHref || !got[3].Current {
		t.Fatalf("current = %+v", got[3])
	}
}

func TestReadOnlyBreadcrumbsInstance(t *testing.T) {
	wantStream := strings.TrimSuffix(readOnlyStagePath(org.Scope{Org: "acme", Stream: "wf-a"}), "/")
	wantInst := readOnlyInstancePath(org.Scope{Org: "acme", Stream: "wf-a"}, "inst-1")
	got := readOnlyInstanceBreadcrumbs(titledStage("wf-a", "Alpha Stream"), "inst-1", "Batch 1")
	if len(got) != 5 {
		t.Fatalf("len(Items) = %d, want 5", len(got))
	}
	if got[3].Label.Key != "stream_breadcrumb_stream" || got[3].Label.Args[1] != "Alpha Stream" || got[3].Href != wantStream {
		t.Fatalf("stream crumb = %+v", got[3])
	}
	if got[4].Label.Key != "stream_breadcrumb_instance" || got[4].Label.Args[1] != "Batch 1" || got[4].Href != wantInst || !got[4].Current {
		t.Fatalf("instance crumb = %+v", got[4])
	}
}

func TestStagePath(t *testing.T) {
	if got := stagePath("  wf-a  "); got != "/my/streams/wf-a" {
		t.Fatalf("stagePath = %q", got)
	}
}

func TestReadOnlyStagePath(t *testing.T) {
	cases := []struct {
		org, stream, want string
	}{
		{"feragame", "pv-recovery", "/admin/streams/org/feragame/pv-recovery/"},
		{"  feragame  ", "  pv-recovery  ", "/admin/streams/org/feragame/pv-recovery/"},
		{"acme", "intake", "/admin/streams/org/acme/intake/"},
	}
	for _, tc := range cases {
		if got := readOnlyStagePath(org.Scope{Org: tc.org, Stream: tc.stream}); got != tc.want {
			t.Fatalf("readOnlyStagePath(%q, %q) = %q, want %q", tc.org, tc.stream, got, tc.want)
		}
	}
}

func TestReadOnlyInstancePath(t *testing.T) {
	cases := []struct {
		org, stream, instance, want string
	}{
		{"feragame", "pv-recovery", "261102-1", "/admin/streams/org/feragame/pv-recovery/261102-1/"},
		{"  feragame  ", "  pv-recovery  ", "  T1  ", "/admin/streams/org/feragame/pv-recovery/T1/"},
		{"acme", "intake", "inst-9", "/admin/streams/org/acme/intake/inst-9/"},
	}
	for _, tc := range cases {
		if got := readOnlyInstancePath(org.Scope{Org: tc.org, Stream: tc.stream}, tc.instance); got != tc.want {
			t.Fatalf("readOnlyInstancePath(%q, %q, %q) = %q, want %q", tc.org, tc.stream, tc.instance, got, tc.want)
		}
	}
}

func TestStageEventsPath(t *testing.T) {
	got := stageEventsPath(org.FeragameScope())
	want := "/api/org/events?stream=pv-recovery&org=feragame"
	if got != want {
		t.Fatalf("stageEventsPath = %q, want %q", got, want)
	}
}

func TestNormalizeOptionalText(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"":          "",
		"  ":        "",
		"None":      "",
		"none":      "",
		" null ":    "",
		"nil":       "",
		"undefined": "",
		"Real copy": "Real copy",
		" None yet": "None yet",
	}
	for in, want := range cases {
		if got := (Stage{Config: org.OrgConfig{Stream: &org.StreamConfig{Description: in}}}).description(); got != want {
			t.Fatalf("description of %q = %q, want %q", in, got, want)
		}
	}
}

func TestStreamPreviewDialogMarkup(t *testing.T) {
	tmpl := stageVisitor(t, "en")

	var out bytes.Buffer
	view := stageView{
		Base: page.Base{
			WorkflowName: "Org stream",
		},
		PreviewIframeSrc: "/app/pv-recovery/preview",
	}
	if err := tmpl.ExecuteTemplate(&out, "home_body", view); err != nil {
		t.Fatalf("render home_body: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`id="stream-preview-dialog"`,
		`class="dialog-card"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in stream preview dialog markup, got:\n%s", want, body)
		}
	}

	previewStart := strings.Index(body, `stream-preview-body`)
	if previewStart == -1 {
		t.Fatalf("expected stream-preview-body, got:\n%s", body)
	}
	// Nested loading empty-state + iframe; take through the iframe close tag.
	previewSlice := body[previewStart:]
	iframeEnd := strings.Index(previewSlice, `</iframe>`)
	if iframeEnd == -1 {
		t.Fatalf("expected iframe in org preview body, got:\n%s", previewSlice)
	}
	previewBody := previewSlice[:iframeEnd+len(`</iframe>`)]
	for _, want := range []string{
		`stream-preview-body--iframe`,
		`data-preview-state="loading"`,
		`data-stream-preview-loading`,
		`stream-preview-loading`,
		stageText(t, "stream_chrome_preview_loading"),
		`<iframe`,
		`data-stream-preview-iframe`,
		`src="/app/pv-recovery/preview"`,
		`title="` + stageText(t, "stream_chrome_preview_title", "name", "Org stream") + `"`,
	} {
		if !strings.Contains(previewBody, want) {
			t.Fatalf("expected %q in org preview body, got:\n%s", want, previewBody)
		}
	}
}

func TestStreamHomeHeaderHoldsPreviewThenStart(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	render := func(view stageView) string {
		t.Helper()
		view.WorkflowName, view.WorkflowDescription = "Demo workflow", "What it does"
		var out bytes.Buffer
		if err := tmpl.ExecuteTemplate(&out, "home_body", view); err != nil {
			t.Fatalf("render home_body: %v", err)
		}
		return out.String()
	}

	body := render(stageView{
		PreviewIframeSrc: "/app/demo/preview",
		OrgEventsURL:     "/my/streams/demo/org-events",
		Start:            &startInstanceView{StartAction: "/my/streams/demo/instance/start"},
		Org:              tabView{LiveRefresh: true},
	})
	assertStageHTML(t, body, `data-org-events-url="/my/streams/demo/org-events" data-stream-list-live="1"`)
	at := -1
	for _, want := range []string{
		`class="page-header-head"`,
		"<h1>Demo workflow</h1>",
		"<p>What it does</p>",
		`class="page-header-actions"`,
		stageText(t, "stream_chrome_view_preview"),
		`action="/my/streams/demo/instance/start"`,
		`id="stream-dashboard-results"`,
	} {
		next := strings.Index(body, want)
		if next <= at {
			t.Fatalf("%q must come next in the page, got:\n%s", want, body)
		}
		at = next
	}

	bare := render(stageView{})
	for _, unwanted := range []string{"stream-preview-dialog", "/instance/start", "data-stream-list-live"} {
		if strings.Contains(bare, unwanted) {
			t.Fatalf("a viewer with nothing to preview or start must not get %q, got:\n%s", unwanted, bare)
		}
	}
}

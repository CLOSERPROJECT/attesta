package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
)

func newAdminOrgStreamServer(t *testing.T) *Server {
	t.Helper()
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		now:        func() time.Time { return now },
	}
	server.ensureOrgStores()
	seedAdminOrgMatrix(t, server)
	return server
}

// Seed plant day is 2026-11-02; align clock so default History window includes it (same as /my).
func newAdminOrgStreamServerAligned(t *testing.T) *Server {
	t.Helper()
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		now:        func() time.Time { return now },
	}
	server.ensureOrgStores()
	seedAdminOrgMatrix(t, server)
	return server
}

// seedAdminOrgMatrix stages the parallel-truck matrix through SeedDemo; the
// fixed SeedTruckID & co. are what the HTML deep-link asserts rely on.
func seedAdminOrgMatrix(t *testing.T, server *Server) {
	t.Helper()
	if _, err := org.SeedDemo(t.Context(), server.orgDomains, server.orgConfigs, org.SeedOptions{
		Target:  org.SeedTargetFeragameDomain,
		Staging: org.MatrixSeedStaging(),
		DPPs:    server.orgDPPs, Files: server.orgFiles,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestHandleAdminOrgStreamListRequiresPlatformAdmin(t *testing.T) {
	server := newAdminOrgStreamServer(t)
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	server.identity = accesstest.People(now, map[string]access.User{
		"member-session": {
			Email: "member@example.com", OrgSlug: "feragame",
			RoleSlugs: []string{"administration"}, Status: "active",
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/pv-recovery/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "member-session"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestHandleAdminOrgStreamListRendersInstances(t *testing.T) {
	server := newAdminOrgStreamServerAligned(t)

	req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/pv-recovery/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `id="stream-act-now"`) {
		t.Fatalf("admin list must show Act now section, got:\n%s", body)
	}
	if !strings.Contains(body, org.SeedTruckID) {
		t.Fatalf("Act now must include seeded truck %s, got:\n%s", org.SeedTruckID, body)
	}
	if !strings.Contains(body, org.SeedTruckBID) {
		t.Fatalf("Act now must include seeded truck B %s, got:\n%s", org.SeedTruckBID, body)
	}
	wantHref := `href="/admin/streams/org/feragame/pv-recovery/` + org.SeedTruckID + `/"`
	if !strings.Contains(body, wantHref) {
		t.Fatalf("Act now card DetailHref must be admin instance path %q, got:\n%s", wantHref, body)
	}
	if strings.Contains(body, "stream-act-now-group-heading") || strings.Contains(body, "For you") {
		t.Fatalf("the observer sees one open list with no For you, got:\n%s", body)
	}
	if strings.Contains(body, `href="/app/`) {
		t.Fatalf("admin Act now must not deep-link Task paths under /app/, got:\n%s", body)
	}
	if strings.Contains(body, "/my/streams/") {
		t.Fatalf("admin list must not link into /my/streams/…, got:\n%s", body)
	}
	if strings.Contains(body, "New instance") || strings.Contains(body, "data-start-stream-name") ||
		strings.Contains(body, "/instance/start") {
		t.Fatalf("admin list must not expose Start, got:\n%s", body)
	}
	if strings.Contains(body, `stream-instance-card-progress-line`) || strings.Contains(body, `role="progressbar"`) {
		t.Fatalf("admin present board must not render progress-card markup, got:\n%s", body)
	}
	if strings.Contains(body, `name="filter"`) || strings.Contains(body, `stream-status-filter`) {
		t.Fatalf("admin present board must not expose status filter rail, got:\n%s", body)
	}
	if strings.Contains(body, `id="stream-history"`) {
		t.Fatalf("admin list must open on Act now, not History, got:\n%s", body)
	}
	wantHistoryTab := `href="/admin/streams/org/feragame/pv-recovery/?tab=history"`
	if !strings.Contains(body, `class="stream-board-tab is-active"`) || !strings.Contains(body, wantHistoryTab) {
		t.Fatalf("admin list must paint Act now and History tabs on the admin path, want %s, got:\n%s", wantHistoryTab, body)
	}
	if !strings.Contains(body, `data-stream-list-live="1"`) {
		t.Fatalf("admin list must enable LiveUpdates, got:\n%s", body)
	}
	wantEventsURL := `data-org-events-url="/api/org/events?stream=pv-recovery&amp;org=feragame"`
	if !strings.Contains(body, wantEventsURL) {
		t.Fatalf("admin list must stamp org events URL, want %s, got:\n%s", wantEventsURL, body)
	}
	if strings.Contains(body, `data-org-scope=`) || strings.Contains(body, `data-org-events-stream=`) {
		t.Fatalf("admin list must not expose split scope/stream attrs, got:\n%s", body)
	}
	if strings.Contains(body, "View preview") || strings.Contains(body, `id="stream-preview-dialog"`) {
		t.Fatalf("admin list must omit SPA preview (read-only path policy), got:\n%s", body)
	}
	if strings.Contains(body, `/app/pv-recovery/preview`) {
		t.Fatalf("admin list must not iframe AppOrgPreviewPath, got:\n%s", body)
	}
	assertNoOrgScopeCookie(t, rec)

	lotReq := httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/pv-recovery/?tab=history&view=rows", nil)
	lotReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	lotRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(lotRec, lotReq)
	if lotRec.Code != http.StatusOK {
		t.Fatalf("History tab status = %d", lotRec.Code)
	}
	lotBody := lotRec.Body.String()
	if !strings.Contains(lotBody, org.SeedLoadCOID) {
		t.Fatalf("History rows must list locked lot %s, got:\n%s", org.SeedLoadCOID, lotBody)
	}
	if !strings.Contains(lotBody, `id="stream-history"`) || strings.Contains(lotBody, `id="stream-act-now"`) {
		t.Fatalf("History tab must render History only, got:\n%s", lotBody)
	}
	if !strings.Contains(lotBody, `href="/admin/streams/org/feragame/pv-recovery/"`) {
		t.Fatalf("History tab must link back to the Act now tab on the admin path, got:\n%s", lotBody)
	}
	// The staged lot has a passport, so its row links the Digital Link badge; the admin
	// instance link is covered by TestMapOrgHistoryViewRowLinksFollowPaths.
	if !strings.Contains(lotBody, "/21/"+org.SeedLoadCOID+`"`) {
		t.Fatalf("lot row must link its Digital Link, got:\n%s", lotBody)
	}
	if want := `href="` + adminOrgStreamInstancePath("feragame", "pv-recovery", org.SeedTruckID) + `"`; !strings.Contains(lotBody, want) {
		t.Fatalf("admin lot row must link the admin instance page %s, got:\n%s", want, lotBody)
	}
	if strings.Contains(lotBody, org.AppOrgInstancePath("pv-recovery", org.SeedTruckID)) {
		t.Fatalf("admin History must not use AppOrgInstancePath, got:\n%s", lotBody)
	}
}

type countingOrgConfigStore struct {
	org.ConfigStore
	active int
	gets   int
}

func (s *countingOrgConfigStore) ActiveVersion(ctx context.Context, scope org.Scope) (string, error) {
	s.active++
	return s.ConfigStore.ActiveVersion(ctx, scope)
}

func (s *countingOrgConfigStore) Get(ctx context.Context, scope org.Scope, version string) (org.OrgConfig, error) {
	s.gets++
	return s.ConfigStore.Get(ctx, scope, version)
}

func TestHandleAdminOrgStreamListLoadsActiveConfigOnce(t *testing.T) {
	server := newAdminOrgStreamServerAligned(t)
	counted := &countingOrgConfigStore{ConfigStore: server.orgConfigs}
	server.orgConfigs = counted

	req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/pv-recovery/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if counted.active != 1 || counted.gets != 1 {
		t.Fatalf("Active Config loads = active:%d gets:%d, want 1 each (handler only)", counted.active, counted.gets)
	}
}

func TestBuildOrgWorkflowHomeViewWithSkipsReloadWhenOrgConfigSet(t *testing.T) {
	server := newAdminOrgStreamServer(t)
	scope := org.FeragameScope()
	orgCfg, err := server.stagePages().loadOrgActiveConfig(t.Context(), scope)
	if err != nil {
		t.Fatalf("loadOrgActiveConfig: %v", err)
	}
	counted := &countingOrgConfigStore{ConfigStore: server.orgConfigs}
	server.orgConfigs = counted

	cfg := runtimeConfigFromOrgStream(orgCfg, scope.Org)
	pathBase := strings.TrimSuffix(adminOrgStreamPath(scope.Org, scope.Stream), "/")
	admin := &access.User{Email: "admin@example.com", RoleSlugs: []string{"platform-admin"}}
	req := httptest.NewRequest(http.MethodGet, pathBase+"/", nil)
	_ = server.stagePages().buildOrgWorkflowHomeViewWith(t.Context(), req, admin, scope.Stream, cfg, orgWorkflowHomeOptions{
		Scope:     scope,
		PathBase:  pathBase,
		Present:   adminOrgStreamPageMode(scope.Org, scope.Stream, pathBase),
		OrgConfig: &orgCfg,
	})
	if counted.active != 0 || counted.gets != 0 {
		t.Fatalf("preloaded OrgConfig still hit store active:%d gets:%d", counted.active, counted.gets)
	}
}

func TestHandleAdminOrgStreamListUnknownNotFound(t *testing.T) {
	server := newAdminOrgStreamServer(t)

	req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/missing-org/pv-recovery/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown org status = %d, want 404", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/missing-stream/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec = httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown stream status = %d, want 404", rec.Code)
	}
}

func TestHandleAdminOrgStreamInstanceReadOnly(t *testing.T) {
	server := newAdminOrgStreamServer(t)

	path := "/admin/streams/org/feragame/pv-recovery/" + org.SeedTruckID + "/"
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, org.SeedTruckID) {
		t.Fatalf("detail must show instance id, got:\n%s", body)
	}
	if !strings.Contains(body, "stream-timeline") && !strings.Contains(body, "process-page") {
		t.Fatalf("detail must render process/timeline chrome, got:\n%s", body)
	}
	if strings.Contains(body, `href="/app/`) {
		t.Fatalf("detail must not deep-link PA into /app, got:\n%s", body)
	}
	if strings.Contains(body, "/my/streams/") {
		t.Fatalf("detail must not link into /my/streams/…, got:\n%s", body)
	}
	if strings.Contains(body, "End stream") || strings.Contains(body, "terminate-process-dialog") {
		t.Fatalf("detail must not expose terminate, got:\n%s", body)
	}
	if strings.Contains(body, `data-live-updates="1"`) {
		t.Fatalf("detail must leave LiveUpdates off, got:\n%s", body)
	}
	if strings.Contains(body, `data-org-events-url=`) {
		t.Fatalf("detail must not stamp org events URL (list SSE only), got:\n%s", body)
	}
}

func TestHandleAdminOrgStreamInstanceMissingNotFound(t *testing.T) {
	server := newAdminOrgStreamServer(t)

	req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/pv-recovery/missing-instance/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestHandleAdminOrgStreamMutationsFailClosed(t *testing.T) {
	server := newAdminOrgStreamServer(t)
	base := "/admin/streams/org/feragame/pv-recovery/" + org.SeedTruckID

	for _, tc := range []struct {
		method, path string
	}{
		{http.MethodPost, "/admin/streams/org/feragame/pv-recovery/instance/start"},
		{http.MethodPost, base + "/terminate"},
		{http.MethodPost, base + "/substep/1.1/complete"},
		{http.MethodPost, base + "/delete"},
		{http.MethodGet, base + "/substep/1.1/override"},
		{http.MethodPost, "/admin/streams/org/feragame/pv-recovery/delete"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s status = %d, want 404 or 405", tc.method, tc.path, rec.Code)
		}
	}
}

func TestAdminOrgStreamMuxDeepLinks(t *testing.T) {
	// Cold-open UAT: resolve ADR-0017 Org admin URLs via the real mux (no catalog click).
	server := newAdminOrgStreamServerAligned(t)
	mux := testMux(server)
	listPath := adminOrgStreamPath("feragame", "pv-recovery")
	instancePath := adminOrgStreamInstancePath("feragame", "pv-recovery", org.SeedTruckID)

	t.Run("list", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, listPath, nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, `id="stream-act-now"`) {
			t.Fatalf("list must show Act now, got:\n%s", body)
		}
		if !strings.Contains(body, org.SeedTruckID) {
			t.Fatalf("list missing seeded truck, got:\n%s", body)
		}
		wantHref := `href="` + instancePath + `"`
		if !strings.Contains(body, wantHref) {
			t.Fatalf("list must link admin instance %q, got:\n%s", wantHref, body)
		}
		if strings.Contains(body, `href="/app/`) {
			t.Fatalf("list must not deep-link Task paths under /app/, got:\n%s", body)
		}
	})

	t.Run("instance", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, instancePath, nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, org.SeedTruckID) {
			t.Fatalf("instance missing id, got:\n%s", body)
		}
		if !strings.Contains(body, "stream-timeline") && !strings.Contains(body, "process-page") {
			t.Fatalf("instance must render process/timeline chrome, got:\n%s", body)
		}
		if strings.Contains(body, "/my/streams/") || strings.Contains(body, `href="/app/`) {
			t.Fatalf("instance must stay under admin Org paths, got:\n%s", body)
		}
	})
}

// A done board has no act-now nest, so the admin page opens every nest itself
// instead of relying on a server-stamped expanded flag in the shared DTO.
func TestAdminOrgDoneInstanceOpensEveryNest(t *testing.T) {
	steps := []org.TimelineStepDTO{
		{
			StepID: "1", Title: "Intake", SubstepCount: 1,
			Substeps: []org.TimelineSubstepDTO{{SubstepID: "1.1", Title: "Arrive", Status: "done"}},
		},
		{
			StepID: "2", Title: "Lots", SubstepCount: 1,
			Rows: []org.TimelineRowDTO{{
				ID: "L1", Label: "Lot L1",
				Substeps: []org.TimelineSubstepDTO{{SubstepID: "2.1", Title: "Weigh", Status: "done"}},
			}},
		},
	}
	tmpl := parseTestTemplates(t)
	render := func(status string) string {
		var out strings.Builder
		if err := tmpl.ExecuteTemplate(&out, "stream_timeline", timelineStepsFromDTO(steps, status)); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	count := func(body, class string) (total, open int) {
		for _, tag := range strings.Split(body, "<details")[1:] {
			head := tag[:strings.Index(tag, ">")]
			if !strings.Contains(head, `class="`+class+`"`) {
				continue
			}
			total++
			if strings.Contains(head, "open") {
				open++
			}
		}
		return total, open
	}

	body := render(org.StreamInstanceDone)
	if total, open := count(body, "stream-timeline-step"); total != 2 || open != total {
		t.Fatalf("steps open %d of %d, want all\n%s", open, total, body)
	}
	if total, open := count(body, "stream-timeline-row-accordion"); total != 1 || open != total {
		t.Fatalf("rows open %d of %d, want all\n%s", open, total, body)
	}
	if _, open := count(render(org.StreamInstanceActive), "stream-timeline-step"); open != 0 {
		t.Fatalf("active board must keep only act-now nests open, got %d open", open)
	}
}

// The admin page opens a done instance's nests through its own wiring, not through the DTO.
func TestAdminOrgDoneInstancePageOpensEveryNest(t *testing.T) {
	server := newAdminOrgStreamServer(t)
	scope := org.Scope{Org: "feragame", Stream: "pv-recovery"}
	orgCfg, err := server.stagePages().loadOrgActiveConfig(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	domain, err := org.ReadStreamInstanceDomain(t.Context(), server.orgDomains, orgCfg, scope, org.SeedTruckID)
	if err != nil {
		t.Fatal(err)
	}
	// Only the anchor step, every Task submitted: the instance is done.
	stream := *orgCfg.Stream
	stream.Steps = stream.Steps[:1]
	orgCfg.Stream = &stream
	for _, inst := range domain.JobInstances {
		jobVal, _ := orgCfg.Jobs.Get(inst.JobID)
		job, _ := org.AsJob(jobVal)
		for _, taskID := range org.OrderedTaskIDs(job.Tasks) {
			domain.Submissions = append(domain.Submissions, org.Submission{
				JobID: inst.JobID, TaskID: taskID, JobInstanceID: inst.ID,
				Timestamp: "2026-11-02T12:00:00Z", UserID: "u", Facts: map[string]any{},
			})
		}
	}

	if got, ok := org.ProjectStreamInstanceSummary(orgCfg, domain, org.OperatorIdentity{Org: scope.Org}, org.SeedTruckID); !ok || got.Status != org.StreamInstanceDone {
		t.Fatalf("instance = %+v, %v; want it done", got, ok)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/pv-recovery/"+org.SeedTruckID+"/", nil)
	view := server.stagePages().buildAdminOrgInstancePageView(req, &access.User{}, "feragame", "pv-recovery", org.SeedTruckID, orgCfg, domain, runtimeConfigFromOrgStream(orgCfg, "feragame"))
	if len(view.Timeline) == 0 {
		t.Fatal("want a done board with steps")
	}
	var out strings.Builder
	if err := parseTestTemplates(t).ExecuteTemplate(&out, "stream_timeline", view.Timeline); err != nil {
		t.Fatal(err)
	}
	steps := strings.Split(out.String(), `<details class="stream-timeline-step"`)[1:]
	if len(steps) == 0 {
		t.Fatalf("no timeline steps rendered\n%s", out.String())
	}
	for _, step := range steps {
		if head := step[:strings.Index(step, ">")]; !strings.Contains(head, "open") {
			t.Fatalf("done board step is collapsed: %q", head)
		}
	}
}

// An instance somebody ended early is not finished: the page says who ended it and why.
func TestAdminOrgEndedInstancePageSaysWhoEndedItAndWhy(t *testing.T) {
	server := newAdminOrgStreamServer(t)
	scope := org.Scope{Org: "feragame", Stream: "pv-recovery"}
	orgCfg, err := server.stagePages().loadOrgActiveConfig(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	domain, err := org.ReadStreamInstanceDomain(t.Context(), server.orgDomains, orgCfg, scope, org.SeedTruckID)
	if err != nil {
		t.Fatal(err)
	}
	for i, inst := range domain.JobInstances {
		if inst.JobID == orgCfg.Stream.Instance.Job && inst.ID == org.SeedTruckID {
			domain.JobInstances[i].Closing = org.Closing{Instance: inst.ID, At: time.Date(2026, 11, 2, 18, 0, 0, 0, time.UTC)}
			domain.JobInstances[i].Outcome = org.Outcome{Key: "rejected", Reason: "wet\ncardboard", UserName: "Olga B."}
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/pv-recovery/"+org.SeedTruckID+"/", nil)
	view := server.stagePages().buildAdminOrgInstancePageView(req, &access.User{}, "feragame", "pv-recovery", org.SeedTruckID, orgCfg, domain, runtimeConfigFromOrgStream(orgCfg, "feragame"))
	var out strings.Builder
	if err := parseTestTemplates(t).ExecuteTemplate(&out, "process_body", view); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	for _, want := range []string{
		">rejected<",
		">wet\ncardboard<",
		testCatalogT(t, "ended_by", "name", "Olga B."),
		`datetime="2026-11-02T18:00:00Z"`,
		testCatalogT(t, "ended_notice_no_passport"),
		testCatalogT(t, "stream_status_not_done"),
		testCatalogT(t, "substep_not_done"),
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page missing %q", want)
		}
	}
	if strings.Contains(body, ">"+testCatalogT(t, "stream_status_upcoming")+"<") {
		t.Error("a Task never done must not read as upcoming")
	}
	for _, step := range strings.Split(body, `<details class="stream-timeline-step"`)[1:] {
		if head := step[:strings.Index(step, ">")]; !strings.Contains(head, "open") {
			t.Errorf("step is collapsed: %q", head)
		}
	}
	if t.Failed() {
		t.Log(body)
	}
}

func TestAdminOrgStreamInstanceWhileTheDomainStoreIsDown(t *testing.T) {
	server := newAdminOrgStreamServer(t)
	server.orgDomains = failingStreamDomainStore{DomainStore: server.orgDomains, stream: "pv-recovery"}
	logs := captureLog(t)

	req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/pv-recovery/missing-instance/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError || rec.Body.String() != "failed to load stream\n" {
		t.Fatalf("%d %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(logs.String(), "domain store down") {
		t.Fatalf("the store error is not logged:\n%s", logs)
	}
}

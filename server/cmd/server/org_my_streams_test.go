package main

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestOrgDiscoveryVisibleOnlyToOwningOrg(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	store := taxonomy.NewMemoryStore()
	server := &Server{
		authorizer:  fakeAuthorizer{},
		store:       store,
		tmpl:        parseTestTemplates(t),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	seedOrgDemo(t, server)

	ownerSession := "org-discovery-owner"
	otherSession := "org-discovery-other"
	server.identity = testIdentityForSessions(now, map[string]AccountUser{
		ownerSession: {
			ID: primitive.NewObjectID(), Email: "owner@example.com", OrgSlug: "feragame",
			RoleSlugs: []string{"administration"}, Status: "active", CreatedAt: now,
		},
		otherSession: {
			ID: primitive.NewObjectID(), Email: "other@example.com", OrgSlug: "other-org",
			RoleSlugs: []string{"operator"}, Status: "active", CreatedAt: now,
		},
	})

	ownerReq := httptest.NewRequest(http.MethodGet, "/my", nil)
	ownerReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: ownerSession})
	ownerRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(ownerRec, ownerReq)
	if ownerRec.Code != http.StatusOK {
		t.Fatalf("owner status = %d", ownerRec.Code)
	}
	ownerBody := ownerRec.Body.String()
	wantHref := `href="/my/streams/pv-recovery/"`
	if !strings.Contains(ownerBody, "Recupero materiali da pannelli fotovoltaici") || !strings.Contains(ownerBody, wantHref) {
		t.Fatalf("owner must see Org discovery card, got:\n%s", ownerBody)
	}
	if !strings.Contains(ownerBody, "Ingresso camion, registrazione lotti FIR e recupero materiali da pannelli fotovoltaici a fine vita") {
		t.Fatalf("owner card must use stream description, got:\n%s", ownerBody)
	}

	otherReq := httptest.NewRequest(http.MethodGet, "/my", nil)
	otherReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: otherSession})
	otherRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(otherRec, otherReq)
	if otherRec.Code != http.StatusOK {
		t.Fatalf("other status = %d", otherRec.Code)
	}
	otherBody := otherRec.Body.String()
	if strings.Contains(otherBody, "Recupero materiali da pannelli fotovoltaici") || strings.Contains(otherBody, "org-pv-recovery") {
		t.Fatalf("other org must not see feragame Org stream, got:\n%s", otherBody)
	}
}

func TestOrgDiscoveryLinksOrgStreamToDashboard(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	server := &Server{
		authorizer:  fakeAuthorizer{},
		store:       taxonomy.NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	seedOrgDemo(t, server)
	sessionID := "org-single-stream"
	server.identity = testIdentityForSessions(now, map[string]AccountUser{
		sessionID: {
			ID: primitive.NewObjectID(), Email: "admin@feragame.test", OrgSlug: "feragame",
			RoleSlugs: []string{"administration"}, Status: "active", CreatedAt: now,
		},
	})

	items, err := server.listDiscoveryStreams(t.Context(), &AccountUser{
		OrgSlug: "feragame", RoleSlugs: []string{"administration"}, Status: "active",
	})
	if err != nil {
		t.Fatal(err)
	}
	var recovery *StreamDiscoveryItem
	for i := range items {
		if items[i].WorkflowKey == "pv-recovery" {
			recovery = &items[i]
		}
	}
	if recovery == nil {
		t.Fatalf("org-pv-recovery missing from discovery: %#v", items)
	}
	if recovery.Href != "/my/streams/pv-recovery/" {
		t.Fatalf("Org stream shortcut Href = %q", recovery.Href)
	}
}

const (
	orgDashboardSession         = "org-dashboard"
	orgDashboardObserverSession = "org-dashboard-observer"
)

func newOrgDashboardServer(t *testing.T) *Server {
	t.Helper()
	// Seed plant day is 2026-11-02; align server clock so default History window includes it.
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	server := &Server{
		authorizer:  fakeAuthorizer{},
		store:       taxonomy.NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	server.ensureOrgStores()
	cfg, err := org.SeedDemo(t.Context(), server.orgDomains, server.orgConfigs, org.SeedOptions{
		Target:  org.SeedTargetFeragameDomain,
		Staging: org.MatrixSeedStaging(),
		DPPs:    server.orgDPPs, Files: server.orgFiles,
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Stream == nil || cfg.Stream.Key != "pv-recovery" || cfg.Stream.History == nil {
		t.Fatalf("seed stream/history = %#v", cfg.Stream)
	}
	server.identity = testIdentityForSessions(now, map[string]AccountUser{
		orgDashboardSession: {
			ID: primitive.NewObjectID(), Email: "admin@feragame.test", OrgSlug: "feragame",
			RoleSlugs: []string{"administration", "logistic", "line"}, Status: "active", CreatedAt: now,
		},
		orgDashboardObserverSession: {
			ID: primitive.NewObjectID(), Email: "observer@feragame.test", OrgSlug: "feragame",
			RoleSlugs: nil, Status: "active", CreatedAt: now,
		},
	})
	return server
}

func getOrgDashboard(t *testing.T, server *Server, session, target string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d body=%s", target, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func TestOrgDashboardDefaultsToActNowTab(t *testing.T) {
	server := newOrgDashboardServer(t)
	body := getOrgDashboard(t, server, orgDashboardSession, "/my/streams/pv-recovery/")
	if !strings.Contains(body, `id="stream-act-now"`) {
		t.Fatalf("dashboard must show Act now section, got:\n%s", body)
	}
	if strings.Contains(body, `id="stream-history"`) {
		t.Fatalf("default tab must not render History, got:\n%s", body)
	}
	if !strings.Contains(body, `class="stream-board-tab is-active"`) ||
		!strings.Contains(body, `href="/my/streams/pv-recovery/?tab=history"`) {
		t.Fatalf("dashboard must paint both tabs with Act now active, got:\n%s", body)
	}
	if !strings.Contains(body, org.SeedTruckID) {
		t.Fatalf("Act now must list staged truck A %s, got:\n%s", org.SeedTruckID, body)
	}
	if !strings.Contains(body, org.SeedTruckBID) {
		t.Fatalf("Act now must list staged truck B %s, got:\n%s", org.SeedTruckBID, body)
	}
	// The viewer holds every Feragame role: truck A has a Task to do now (weigh), and
	// each card is one link to its instance timeline, never to a Task.
	for _, id := range []string{org.SeedTruckID, org.SeedTruckBID} {
		if want := `href="` + org.AppOrgInstancePath("pv-recovery", id) + `"`; !strings.Contains(body, want) {
			t.Fatalf("Act now card must link the timeline of %s with %s, got:\n%s", id, want, body)
		}
	}
	if !strings.Contains(body, "You can act now") || !strings.Contains(body, "For you") {
		t.Fatalf("Act now must group the instances the viewer can act on and name the work, got:\n%s", body)
	}
	if strings.Contains(body, org.AppOrgTaskPath("pv-recovery", org.SeedTruckBID, "intake", org.SeedTruckBID, "weightCheck")) {
		t.Fatalf("Act now must not deep-link Task paths, got:\n%s", body)
	}
	if strings.Contains(body, `stream-instance-card-progress-line`) || strings.Contains(body, `role="progressbar"`) {
		t.Fatalf("Org present board must not render progress-card markup, got:\n%s", body)
	}
	if strings.Contains(body, `name="filter"`) || strings.Contains(body, `stream-status-filter`) {
		t.Fatalf("Org present board must not expose status filter rail, got:\n%s", body)
	}
	if !strings.Contains(body, "View preview") {
		t.Fatalf("Org dashboard must show View preview, got:\n%s", body)
	}
	if !strings.Contains(body, `id="stream-preview-dialog"`) {
		t.Fatalf("Org dashboard must include stream-preview-dialog, got:\n%s", body)
	}
	wantPreviewSrc := `src="/app/pv-recovery/preview?org=feragame"`
	if !strings.Contains(body, wantPreviewSrc) || !strings.Contains(body, "<iframe") {
		t.Fatalf("Org dashboard preview must iframe %s, got:\n%s", wantPreviewSrc, body)
	}
	if strings.Contains(body, `data-org-scope=`) || strings.Contains(body, `data-org-events-stream=`) {
		t.Fatalf("Org dashboard must not expose split scope/stream attrs, got:\n%s", body)
	}

	obsBody := getOrgDashboard(t, server, orgDashboardObserverSession, "/my/streams/pv-recovery/")
	// A viewer with no roles has no substep on any instance, so nothing is listed.
	if strings.Contains(obsBody, `class="stream-act-now-card"`) || !strings.Contains(obsBody, "Nothing needs action right now") {
		t.Fatalf("role-less viewer must see the empty state, got:\n%s", obsBody)
	}
	if strings.Contains(obsBody, "Waiting since") {
		t.Fatalf("Act now must not paint WaitSince, got:\n%s", obsBody)
	}
}

func TestOrgDashboardHistoryTab(t *testing.T) {
	server := newOrgDashboardServer(t)
	body := getOrgDashboard(t, server, orgDashboardSession, "/my/streams/pv-recovery/?tab=history&view=rows")
	if !strings.Contains(body, `id="stream-history"`) {
		t.Fatalf("History tab must show History section, got:\n%s", body)
	}
	if strings.Contains(body, `id="stream-act-now"`) || strings.Contains(body, `stream-act-now-card`) {
		t.Fatalf("History tab must not render Act now, got:\n%s", body)
	}
	activeHistoryTab := regexp.MustCompile(`class="stream-board-tab is-active"\s+href="[^"]*\?tab=history"`)
	if !strings.Contains(body, `href="/my/streams/pv-recovery/"`) || !activeHistoryTab.MatchString(body) {
		t.Fatalf("History tab must be the current page tab, got:\n%s", body)
	}
	// Rows view, named explicitly: closed lots newest first, no date window of its own.
	if !strings.Contains(body, `class="stream-history-table"`) || strings.Contains(body, `class="stream-history-range"`) {
		t.Fatalf("History opens on the rows table without a range picker, got:\n%s", body)
	}
	if !strings.Contains(body, org.SeedLoadCOID) || !strings.Contains(body, `<time datetime="2026-11-02" title="2026-11-02">2 Nov</time>`) {
		t.Fatalf("rows must list locked lot %s with its short plant day, got:\n%s", org.SeedLoadCOID, body)
	}
	for _, want := range []string{"Recuperato", "Netto", "Resa", `class="stream-measure-bar"`, `class="stream-measure-legend"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("rows must paint %q, got:\n%s", want, body)
		}
	}
	// The staged lot has a passport, so its row links the Digital Link badge, and its id
	// links the instance timeline.
	if !strings.Contains(body, `class="stream-dpp-badge" href="/01/`) || !strings.Contains(body, "/21/"+org.SeedLoadCOID+`"`) {
		t.Fatalf("lot row must link its Digital Link, got:\n%s", body)
	}
	if want := `href="` + org.AppOrgInstancePath("pv-recovery", org.SeedTruckID) + `"`; !strings.Contains(body, want) {
		t.Fatalf("lot row id must link the truck timeline %s, got:\n%s", want, body)
	}
	if !strings.Contains(body, `stream-history-view-option`) || !strings.Contains(body, "Lotto") || !strings.Contains(body, "Periodo") {
		t.Fatalf("History must paint Config view labels Lotto/Periodo, got:\n%s", body)
	}

	if def := getOrgDashboard(t, server, orgDashboardSession, "/my/streams/pv-recovery/?tab=history"); !strings.Contains(def, `class="stream-history-range"`) {
		t.Fatalf("History opens on Periodo when the URL names no view, got:\n%s", def)
	}

	totals := getOrgDashboard(t, server, orgDashboardSession, "/my/streams/pv-recovery/?tab=history&view=totals")
	for _, want := range []string{
		`class="stream-history-range"`,
		`name="tab" value="history"`,
		`name="view" value="totals"`,
		"2026-10-27", "2026-11-02",
		`class="stream-history-total-label">Netto<`,
		"Recuperato by materiale",
		`class="stream-history-breakdown-share"`,
	} {
		if !strings.Contains(totals, want) {
			t.Fatalf("totals must paint %q (default window is seven plant days ending today), got:\n%s", want, totals)
		}
	}
	if !strings.Contains(totals, `<time datetime="2026-10-27">27 Oct</time>`) || !strings.Contains(totals, `<time datetime="2026-11-02">2 Nov</time>`) {
		t.Fatalf("the window line must print short days and keep the ISO day in datetime, got:\n%s", totals)
	}
	if strings.Contains(totals, "2026-10-27 →") {
		t.Fatalf("the window line must not print ISO days, got:\n%s", totals)
	}
	if strings.Contains(totals, `<input type="date"`) {
		t.Fatalf("date inputs only appear for a custom range, got:\n%s", totals)
	}
	custom := getOrgDashboard(t, server, orgDashboardSession, "/my/streams/pv-recovery/?tab=history&view=totals&range=custom&from=2026-11-02&to=2026-11-02")
	if !strings.Contains(custom, `<input type="date" name="from" value="2026-11-02">`) || !strings.Contains(custom, "1 lotto") {
		t.Fatalf("custom range must paint its dates and count the day's lot, got:\n%s", custom)
	}
	empty := getOrgDashboard(t, server, orgDashboardSession, "/my/streams/pv-recovery/?tab=history&view=totals&range=custom&from=2026-01-01&to=2026-01-02")
	if !strings.Contains(empty, "No closed work in this range") || !strings.Contains(empty, `class="stream-history-range"`) {
		t.Fatalf("an empty range keeps the picker and says so, got:\n%s", empty)
	}
}

func TestOrgDashboardLiveRefreshOnlyOnActNow(t *testing.T) {
	server := newOrgDashboardServer(t)
	wantEventsURL := `data-org-events-url="/api/org/events?stream=pv-recovery&amp;org=feragame"`
	actNow := getOrgDashboard(t, server, orgDashboardSession, "/my/streams/pv-recovery/")
	if !strings.Contains(actNow, `data-stream-list-live="1"`) || !strings.Contains(actNow, wantEventsURL) {
		t.Fatalf("Act now must refresh live from %s, got:\n%s", wantEventsURL, actNow)
	}
	history := getOrgDashboard(t, server, orgDashboardSession, "/my/streams/pv-recovery/?tab=history")
	if strings.Contains(history, `data-stream-list-live`) {
		t.Fatalf("History must not refresh live, got:\n%s", history)
	}
	if !strings.Contains(history, wantEventsURL) {
		t.Fatalf("History keeps the events URL so a tab switch can resume live refresh, got:\n%s", history)
	}
}

func TestOrgStreamTabsComputeOnlyOpenTab(t *testing.T) {
	server := newOrgDashboardServer(t)
	spy := &spyOrgDomainStore{DomainStore: server.orgDomains}
	server.orgDomains = spy

	// The presenter is asked directly: a full page also reads the Open Domain for
	// the attention dot, whatever the tab.
	orgCfg, err := server.loadOrgActiveConfig(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	present := func(query url.Values) {
		t.Helper()
		mode := appOrgStreamPageMode("pv-recovery", "/my/streams/pv-recovery")
		if _, err := server.presentOrgStreamPage(t.Context(), orgCfg, org.FeragameScope(), []string{"administration"}, mode, query, "en"); err != nil {
			t.Fatal(err)
		}
	}

	present(url.Values{})
	if spy.opens == 0 || spy.lists != 0 {
		t.Fatalf("Act now: GetOpen calls = %d, entity list calls = %d, want some and none", spy.opens, spy.lists)
	}
	*spy = spyOrgDomainStore{DomainStore: spy.DomainStore}
	present(url.Values{orgStreamTabQueryKey: {orgStreamTabHistory}})
	if spy.opens != 0 || spy.lists == 0 {
		t.Fatalf("History: GetOpen calls = %d, entity list calls = %d, want none and some", spy.opens, spy.lists)
	}
}

// spyOrgDomainStore counts reads of the Open Domain (Act now) and of entity lists (History).
type spyOrgDomainStore struct {
	org.DomainStore
	opens, lists int
}

func (s *spyOrgDomainStore) GetOpen(ctx context.Context, scope org.Scope) (org.Domain, error) {
	s.opens++
	return s.DomainStore.GetOpen(ctx, scope)
}

func (s *spyOrgDomainStore) ListEntitiesByCreatedAt(ctx context.Context, scope org.Scope, kind string, from, to time.Time) (org.EntityMap, map[string]org.EntityMeta, error) {
	s.lists++
	return s.DomainStore.ListEntitiesByCreatedAt(ctx, scope, kind, from, to)
}

func (s *spyOrgDomainStore) ListEntitiesNewest(ctx context.Context, scope org.Scope, kind string, after org.EntityCursor, limit int) (org.EntityMap, map[string]org.EntityMeta, error) {
	s.lists++
	return s.DomainStore.ListEntitiesNewest(ctx, scope, kind, after, limit)
}

func (s *spyOrgDomainStore) ListEntitiesByKind(ctx context.Context, scope org.Scope, kind string) (org.EntityMap, map[string]org.EntityMeta, error) {
	s.lists++
	return s.DomainStore.ListEntitiesByKind(ctx, scope, kind)
}

func (s *spyOrgDomainStore) ListEntitiesByRef(ctx context.Context, scope org.Scope, kind, field string, ids []string) (org.EntityMap, map[string]org.EntityMeta, error) {
	s.lists++
	return s.DomainStore.ListEntitiesByRef(ctx, scope, kind, field, ids)
}

func TestOrgPlayRedirectsAndRoleGates(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	server := &Server{
		authorizer:  fakeAuthorizer{},
		store:       taxonomy.NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	seedOrgDemo(t, server)

	adminSession := "org-play-admin"
	lineSession := "org-play-line"
	server.identity = testIdentityForSessions(now, map[string]AccountUser{
		adminSession: {
			ID: primitive.NewObjectID(), Email: "admin@feragame.test", OrgSlug: "feragame",
			RoleSlugs: []string{"administration"}, Status: "active", CreatedAt: now,
		},
		lineSession: {
			ID: primitive.NewObjectID(), Email: "line@feragame.test", OrgSlug: "feragame",
			RoleSlugs: []string{"line"}, Status: "active", CreatedAt: now,
		},
	})

	adminHome := httptest.NewRequest(http.MethodGet, "/my", nil)
	adminHome.AddCookie(&http.Cookie{Name: "attesta_session", Value: adminSession})
	adminHomeRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(adminHomeRec, adminHome)
	adminHomeBody := adminHomeRec.Body.String()
	if !strings.Contains(adminHomeBody, `action="/my/streams/pv-recovery/instance/start"`) {
		t.Fatalf("administration must see Play, got:\n%s", adminHomeBody)
	}

	lineHome := httptest.NewRequest(http.MethodGet, "/my", nil)
	lineHome.AddCookie(&http.Cookie{Name: "attesta_session", Value: lineSession})
	lineHomeRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(lineHomeRec, lineHome)
	if strings.Contains(lineHomeRec.Body.String(), `action="/my/streams/pv-recovery/instance/start"`) {
		t.Fatalf("line role must not see Play for intake start Task")
	}

	startReq := httptest.NewRequest(http.MethodPost, "/my/streams/pv-recovery/instance/start", strings.NewReader(""))
	startReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	startReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: adminSession})
	startRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusSeeOther {
		t.Fatalf("Play status = %d body=%s", startRec.Code, startRec.Body.String())
	}
	if loc := startRec.Header().Get("Location"); loc != "/app/pv-recovery/new" {
		t.Fatalf("Play Location = %q, want /app/pv-recovery/new", loc)
	}

	denied := httptest.NewRequest(http.MethodPost, "/my/streams/pv-recovery/instance/start", strings.NewReader(""))
	denied.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	denied.AddCookie(&http.Cookie{Name: "attesta_session", Value: lineSession})
	deniedRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(deniedRec, denied)
	if deniedRec.Code != http.StatusForbidden {
		t.Fatalf("line Play status = %d, want 403", deniedRec.Code)
	}
}

func TestStageIsClosedToPeopleOutsideItsOrganization(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	server := newMyOrgServer(t)
	truck := arriveIntakeTruck(t, server, myOrgAdminSession)
	now := server.now()
	// Both hold the role that starts the stage: only the Organization is missing.
	server.identity = testIdentityForSessions(now, map[string]AccountUser{
		"other-org": {
			ID: primitive.NewObjectID(), Email: "x@other.test", OrgSlug: "other-org",
			RoleSlugs: []string{"administration"}, Status: "active", CreatedAt: now,
		},
		"unaffiliated": {
			ID: primitive.NewObjectID(), Email: "new@attesta.test",
			RoleSlugs: []string{"administration"}, Status: "active", CreatedAt: now,
		},
	})
	mux := testMux(server)
	before, err := server.orgDomains.GetOpen(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}

	serve := func(session, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if session != "" {
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	stage := "/my/streams/pv-recovery"
	for name, session := range map[string]string{
		"other org": "other-org", "unaffiliated": "unaffiliated", "platform admin": platformAdminSessionValue(),
	} {
		for _, tc := range []struct{ method, path string }{
			{http.MethodGet, stage + "/"},
			{http.MethodGet, stage + "/instance/" + truck},
			{http.MethodPost, stage + "/instance/start"},
		} {
			if rec := serve(session, tc.method, tc.path, ""); rec.Code != http.StatusNotFound {
				t.Errorf("%s: %s %s = %d, want 404", name, tc.method, tc.path, rec.Code)
			}
		}
		rec := serve(session, http.MethodPost, "/api/org/commit?stream=pv-recovery",
			`{"taskPath":"intake/truckArrive","jobInstanceId":"","mint":{"kind":"startingNew"},"value":{"truckWeight":1000}}`)
		if rec.Code < 400 || rec.Code >= 500 {
			t.Errorf("%s: commit = %d, want a refusal; body=%s", name, rec.Code, rec.Body.String())
		}
	}
	for _, path := range []string{stage + "/", stage + "/instance/" + truck} {
		rec := serve("", http.MethodGet, path, "")
		if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/login?next=") {
			t.Errorf("visitor: GET %s = %d %q, want the login page", path, rec.Code, rec.Header().Get("Location"))
		}
	}

	after, err := server.orgDomains.GetOpen(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if len(after.JobInstances) != len(before.JobInstances) || len(after.Submissions) != len(before.Submissions) {
		t.Fatalf("a refused person changed the stage: %d instances, was %d", len(after.JobInstances), len(before.JobInstances))
	}
}

func TestStageAddressesThatDoNotExist(t *testing.T) {
	server := newMyOrgServer(t)
	mux := testMux(server)
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/my/streams/", http.StatusNotFound},
		{http.MethodGet, "/my/streams/unknown/", http.StatusNotFound},
		{http.MethodGet, "/my/streams/pv-recovery/anything", http.StatusNotFound},
		{http.MethodGet, "/my/streams/pv-recovery/instance/", http.StatusNotFound},
		{http.MethodGet, "/my/streams/pv-recovery/instance/T1/anything", http.StatusNotFound},
		{http.MethodGet, "/my/streams/pv-recovery/instance/start", http.StatusMethodNotAllowed},
		{http.MethodGet, "/my/anything", http.StatusNotFound},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: myOrgAdminSession})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s %s = %d, want %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}

func TestStagePageAnswersHTMXWithItsResultsOnly(t *testing.T) {
	server := newMyOrgServer(t)
	body := getMy(t, server, myOrgAdminSession, "/my/streams/pv-recovery/")
	if !strings.Contains(body, `id="stream-dashboard-results"`) {
		t.Fatalf("expected the results section, got:\n%s", body)
	}
	for _, gone := range []string{"<html", `class="page-header`, `id="stream-preview-dialog"`} {
		if strings.Contains(body, gone) {
			t.Fatalf("a partial must not contain %q, got:\n%s", gone, body)
		}
	}
}

func TestStageInstanceAddressLeadsToTheApp(t *testing.T) {
	server := newMyOrgServer(t)
	truck := arriveIntakeTruck(t, server, myOrgAdminSession)
	mux := testMux(server)
	send := func(method, instance string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/my/streams/pv-recovery/instance/"+instance, nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: myOrgAdminSession})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	if rec := send(http.MethodGet, truck); rec.Code != http.StatusFound || rec.Header().Get("Location") != org.AppOrgInstancePath("pv-recovery", truck) {
		t.Fatalf("GET instance = %d %q, want its page in /app", rec.Code, rec.Header().Get("Location"))
	}
	if rec := send(http.MethodGet, "nothing-here"); rec.Code != http.StatusNotFound {
		t.Fatalf("GET unknown instance = %d, want 404", rec.Code)
	}
	if rec := send(http.MethodPost, truck); rec.Code != http.StatusNotFound {
		t.Fatalf("POST instance = %d, want 404", rec.Code)
	}
}

// Follows every address of a stage that /my and the stage pages offer. A stage key
// that starts with "org-" is a key like any other.
func TestEveryStageLinkResolves(t *testing.T) {
	server := newMyOrgServer(t)
	arriveIntakeTruck(t, server, myOrgAdminSession)
	putStage(t, server, org.Scope{Org: "feragame", Stream: "org-intake"}, testStage{
		Title: "Org intake", First: "administration",
	})
	mux := testMux(server)

	links := regexp.MustCompile(`(href|action|hx-get)="([^"]*)"`)
	queue, seen := []string{"GET /my"}, map[string]bool{"GET /my": true}
	for len(queue) > 0 {
		method, target, _ := strings.Cut(queue[0], " ")
		queue = queue[1:]
		req := httptest.NewRequest(method, target, nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: myOrgAdminSession})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		want := http.StatusOK
		if method == http.MethodPost {
			want = http.StatusSeeOther
		}
		if rec.Code != want {
			t.Errorf("%s %s = %d, want %d", method, target, rec.Code, want)
			continue
		}
		for _, m := range links.FindAllStringSubmatch(rec.Body.String(), -1) {
			link := html.UnescapeString(m[2])
			if !strings.HasPrefix(link, "/my/streams/") {
				continue
			}
			next := http.MethodGet + " " + link
			if m[1] == "action" && strings.HasSuffix(link, "/instance/start") {
				next = http.MethodPost + " " + link
			}
			if !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	for _, want := range []string{
		"GET /my/streams/pv-recovery/",
		"POST /my/streams/pv-recovery/instance/start",
		"GET /my/streams/org-intake/",
		"POST /my/streams/org-intake/instance/start",
	} {
		if !seen[want] {
			t.Errorf("no page offers %s; saw %v", want, seen)
		}
	}
}

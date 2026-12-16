package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestOrgCatalogKeyHelpers(t *testing.T) {
	if got := orgCatalogKey("pv-recovery"); got != "org-pv-recovery" {
		t.Fatalf("orgCatalogKey = %q", got)
	}
	key, ok := parseOrgCatalogKey("org-pv-recovery")
	if !ok || key != "pv-recovery" {
		t.Fatalf("parseOrgCatalogKey = %q %v", key, ok)
	}
	if _, ok := parseOrgCatalogKey("abcdef0123456789abcdef01"); ok {
		t.Fatal("hex Formata key must not parse as Org")
	}
}

func TestOrgDiscoveryVisibleOnlyToOwningOrg(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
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
	server.handleHome(ownerRec, ownerReq)
	if ownerRec.Code != http.StatusOK {
		t.Fatalf("owner status = %d", ownerRec.Code)
	}
	ownerBody := ownerRec.Body.String()
	wantHref := `href="/my/streams/org-pv-recovery/"`
	if !strings.Contains(ownerBody, "Recupero materiali da pannelli fotovoltaici") || !strings.Contains(ownerBody, wantHref) {
		t.Fatalf("owner must see Org discovery card, got:\n%s", ownerBody)
	}
	if !strings.Contains(ownerBody, "Ingresso camion, registrazione lotti FIR e recupero materiali da pannelli fotovoltaici a fine vita") {
		t.Fatalf("owner card must use stream description, got:\n%s", ownerBody)
	}
	if strings.Contains(ownerBody, `id="delete-workflow-org-pv-recovery"`) ||
		strings.Contains(ownerBody, "formata-builder?stream=org-pv-recovery") {
		t.Fatalf("Org discovery must hide Formata delete/edit actions, got:\n%s", ownerBody)
	}

	otherReq := httptest.NewRequest(http.MethodGet, "/my", nil)
	otherReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: otherSession})
	otherRec := httptest.NewRecorder()
	server.handleHome(otherRec, otherReq)
	if otherRec.Code != http.StatusOK {
		t.Fatalf("other status = %d", otherRec.Code)
	}
	otherBody := otherRec.Body.String()
	if strings.Contains(otherBody, "Recupero materiali da pannelli fotovoltaici") || strings.Contains(otherBody, "org-pv-recovery") {
		t.Fatalf("other org must not see feragame Org stream, got:\n%s", otherBody)
	}
}

func TestOrgDiscoverySingleStreamLinksToDashboard(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	server := &Server{
		authorizer:  fakeAuthorizer{},
		store:       NewMemoryStore(),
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
	if len(items) != 1 {
		t.Fatalf("discovery len = %d, want 1 Org stream shortcut, got %#v", len(items), items)
	}
	if items[0].Href != "/my/streams/org-pv-recovery/" {
		t.Fatalf("single-stream shortcut Href = %q", items[0].Href)
	}
	if items[0].WorkflowKey != "org-pv-recovery" {
		t.Fatalf("WorkflowKey = %q", items[0].WorkflowKey)
	}
}

func TestOrgDashboardShowsActNowAndHistory(t *testing.T) {
	// Seed plant day is 2026-11-02; align server clock so default History window includes it.
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	server := &Server{
		authorizer:  fakeAuthorizer{},
		store:       NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	server.ensureOrgStores()
	cfg, err := org.SeedDemo(t.Context(), server.orgDomains, server.orgConfigs, org.SeedOptions{
		Scope: org.SeedScopeFeragameConfig,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := org.StageParallelTruckMatrix(t.Context(), server.orgDomains, server.orgConfigs, server.orgDPPs); err != nil {
		t.Fatal(err)
	}
	if cfg.Stream == nil || cfg.Stream.Key != "pv-recovery" || cfg.Stream.History == nil {
		t.Fatalf("seed stream/history = %#v", cfg.Stream)
	}

	sessionID := "org-dashboard"
	observerSession := "org-dashboard-observer"
	server.identity = testIdentityForSessions(now, map[string]AccountUser{
		sessionID: {
			ID: primitive.NewObjectID(), Email: "admin@feragame.test", OrgSlug: "feragame",
			RoleSlugs: []string{"administration", "logistic", "line"}, Status: "active", CreatedAt: now,
		},
		observerSession: {
			ID: primitive.NewObjectID(), Email: "observer@feragame.test", OrgSlug: "feragame",
			RoleSlugs: nil, Status: "active", CreatedAt: now,
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/my/streams/org-pv-recovery/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	server.handleMyRoutes(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `id="stream-act-now"`) {
		t.Fatalf("dashboard must show Act now section, got:\n%s", body)
	}
	if !strings.Contains(body, org.SeedTruckID) {
		t.Fatalf("Act now must list staged truck A %s, got:\n%s", org.SeedTruckID, body)
	}
	if !strings.Contains(body, org.SeedTruckBID) {
		t.Fatalf("Act now must list staged truck B %s, got:\n%s", org.SeedTruckBID, body)
	}
	wantTask := org.AppOrgTaskPath("pv-recovery", org.SeedTruckBID, "intake", org.SeedTruckBID, "weightCheck")
	if !strings.Contains(body, wantTask) {
		t.Fatalf("Act now must deep-link weightCheck under /app, want %s, got:\n%s", wantTask, body)
	}
	if strings.Contains(body, `stream-instance-card-progress-line`) || strings.Contains(body, `role="progressbar"`) {
		t.Fatalf("Org present board must not render progress-card markup, got:\n%s", body)
	}
	if strings.Contains(body, `name="filter"`) || strings.Contains(body, `stream-status-filter`) {
		t.Fatalf("Org present board must not expose status filter rail, got:\n%s", body)
	}
	if !strings.Contains(body, `id="stream-history"`) {
		t.Fatalf("dashboard must show History section when Config has history, got:\n%s", body)
	}
	if !strings.Contains(body, "2026-10-27") || !strings.Contains(body, "2026-11-02") {
		t.Fatalf("default History window must be seven plant days ending today, got:\n%s", body)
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
	if strings.Contains(body, "New instance") || strings.Contains(body, "data-start-stream-name") {
		t.Fatalf("Org Play must not prompt for instance name, got:\n%s", body)
	}
	wantEventsURL := `data-org-events-url="/api/org/events?stream=pv-recovery&amp;org=feragame"`
	if !strings.Contains(body, `data-stream-list-live="1"`) || !strings.Contains(body, wantEventsURL) {
		t.Fatalf("Org dashboard must stamp org domain events URL, want %s, got:\n%s", wantEventsURL, body)
	}
	if strings.Contains(body, `data-workflow-key=`) {
		t.Fatalf("Org dashboard must not use Formata list SSE attrs, got:\n%s", body)
	}
	if strings.Contains(body, `data-org-scope=`) || strings.Contains(body, `data-org-events-stream=`) {
		t.Fatalf("Org dashboard must not expose split scope/stream attrs, got:\n%s", body)
	}

	dayReq := httptest.NewRequest(http.MethodGet, "/my/streams/org-pv-recovery/?zoom=day&from=2026-11-02&to=2026-11-02", nil)
	dayReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	dayRec := httptest.NewRecorder()
	server.handleMyRoutes(dayRec, dayReq)
	if dayRec.Code != http.StatusOK {
		t.Fatalf("day zoom status = %d", dayRec.Code)
	}
	dayBody := dayRec.Body.String()
	// Zoom chrome retired (ADR-0022); Config view labels paint instead. Query still scopes cards.
	if strings.Contains(dayBody, `stream-history-zoom`) {
		t.Fatalf("History must not paint retired zoom chrome, got:\n%s", dayBody)
	}
	if !strings.Contains(dayBody, `stream-history-view-option`) || !strings.Contains(dayBody, "Lotto") || !strings.Contains(dayBody, "Periodo") {
		t.Fatalf("History must paint Config view labels Lotto/Periodo, got:\n%s", dayBody)
	}
	if !strings.Contains(dayBody, "2026-11-02") {
		t.Fatalf("day zoom must render day cards for seed plant day, got:\n%s", dayBody)
	}

	lotReq := httptest.NewRequest(http.MethodGet, "/my/streams/org-pv-recovery/?zoom=lot&from=2026-11-02&to=2026-11-02", nil)
	lotReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	lotRec := httptest.NewRecorder()
	server.handleMyRoutes(lotRec, lotReq)
	if lotRec.Code != http.StatusOK {
		t.Fatalf("lot zoom status = %d", lotRec.Code)
	}
	lotBody := lotRec.Body.String()
	if !strings.Contains(lotBody, org.SeedLoadCOID) {
		t.Fatalf("lot zoom must list locked lot %s, got:\n%s", org.SeedLoadCOID, lotBody)
	}
	wantTimeline := org.AppOrgInstancePath("pv-recovery", org.SeedTruckID)
	if !strings.Contains(lotBody, wantTimeline) {
		t.Fatalf("lot card without Digital Link must fall back to truck timeline %s, got:\n%s", wantTimeline, lotBody)
	}

	obsReq := httptest.NewRequest(http.MethodGet, "/my/streams/org-pv-recovery/", nil)
	obsReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: observerSession})
	obsRec := httptest.NewRecorder()
	server.handleMyRoutes(obsRec, obsReq)
	if obsRec.Code != http.StatusOK {
		t.Fatalf("observer status = %d", obsRec.Code)
	}
	obsBody := obsRec.Body.String()
	// Empty roles still always-emit open anchors; Items stay empty (not RoleBlind).
	if !strings.Contains(obsBody, `class="stream-act-now-card"`) {
		t.Fatalf("role-less viewer must still see Act now cards, got:\n%s", obsBody)
	}
	if strings.Contains(obsBody, wantTask) {
		t.Fatalf("role-less viewer Act now items must omit task hrefs, got:\n%s", obsBody)
	}
	if strings.Contains(obsBody, "stream-act-now-card-wait") || strings.Contains(obsBody, "Waiting since") {
		t.Fatalf("Act now must not paint WaitSince, got:\n%s", obsBody)
	}
}

func TestOrgPlayRedirectsAndRoleGates(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	server := &Server{
		authorizer:  fakeAuthorizer{},
		store:       NewMemoryStore(),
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
	server.handleHome(adminHomeRec, adminHome)
	adminHomeBody := adminHomeRec.Body.String()
	if !strings.Contains(adminHomeBody, `action="/my/streams/org-pv-recovery/instance/start"`) {
		t.Fatalf("administration must see Play, got:\n%s", adminHomeBody)
	}
	if strings.Contains(adminHomeBody, "data-start-stream-name") {
		t.Fatalf("Org Play must be direct (no name field), got:\n%s", adminHomeBody)
	}

	lineHome := httptest.NewRequest(http.MethodGet, "/my", nil)
	lineHome.AddCookie(&http.Cookie{Name: "attesta_session", Value: lineSession})
	lineHomeRec := httptest.NewRecorder()
	server.handleHome(lineHomeRec, lineHome)
	if strings.Contains(lineHomeRec.Body.String(), `action="/my/streams/org-pv-recovery/instance/start"`) {
		t.Fatalf("line role must not see Play for intake start Task")
	}

	startReq := httptest.NewRequest(http.MethodPost, "/my/streams/org-pv-recovery/instance/start", strings.NewReader(""))
	startReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	startReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: adminSession})
	startRec := httptest.NewRecorder()
	server.handleMyRoutes(startRec, startReq)
	if startRec.Code != http.StatusSeeOther {
		t.Fatalf("Play status = %d body=%s", startRec.Code, startRec.Body.String())
	}
	if loc := startRec.Header().Get("Location"); loc != "/app/pv-recovery/new" {
		t.Fatalf("Play Location = %q, want /app/pv-recovery/new", loc)
	}

	denied := httptest.NewRequest(http.MethodPost, "/my/streams/org-pv-recovery/instance/start", strings.NewReader(""))
	denied.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	denied.AddCookie(&http.Cookie{Name: "attesta_session", Value: lineSession})
	deniedRec := httptest.NewRecorder()
	server.handleMyRoutes(deniedRec, denied)
	if deniedRec.Code != http.StatusForbidden {
		t.Fatalf("line Play status = %d, want 403", deniedRec.Code)
	}
}

func TestOrgStreamForeignOrgGetsNotFound(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	server := &Server{
		authorizer:  fakeAuthorizer{},
		store:       NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	seedOrgDemo(t, server)
	sessionID := "org-foreign"
	server.identity = testIdentityForSessions(now, map[string]AccountUser{
		sessionID: {
			ID: primitive.NewObjectID(), Email: "x@other.test", OrgSlug: "other-org",
			RoleSlugs: []string{"operator"}, Status: "active", CreatedAt: now,
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/my/streams/org-pv-recovery/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	server.handleMyRoutes(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestOrgStreamHidesStreamOnlyActions(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	server := &Server{
		authorizer:  fakeAuthorizer{},
		store:       NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	seedOrgDemo(t, server)
	sessionID := "org-hidden-actions"
	server.identity = testIdentityForSessions(now, map[string]AccountUser{
		sessionID: {
			ID: primitive.NewObjectID(), Email: "admin@feragame.test", OrgSlug: "feragame",
			RoleSlugs: []string{"administration"}, Status: "active", CreatedAt: now,
		},
	})

	for _, tc := range []struct {
		method, path string
	}{
		{http.MethodPost, "/my/streams/org-pv-recovery/delete"},
		{http.MethodGet, "/my/streams/org-pv-recovery/events"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		server.handleMyRoutes(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s status = %d, want 404", tc.method, tc.path, rec.Code)
		}
	}
}

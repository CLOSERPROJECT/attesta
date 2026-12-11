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

func newAdminOrgStreamServer(t *testing.T) *Server {
	t.Helper()
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	server := &Server{
		authorizer:  fakeAuthorizer{},
		store:       NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	server.ensureOrgStores()
	if _, err := org.SeedDemo(t.Context(), server.orgDomains, server.orgConfigs, org.SeedOptions{
		WipeDomain: true,
	}); err != nil {
		t.Fatal(err)
	}
	return server
}

func TestHandleAdminOrgStreamListRequiresPlatformAdmin(t *testing.T) {
	server := newAdminOrgStreamServer(t)
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	server.identity = testIdentityForSessions(now, map[string]AccountUser{
		"member-session": {
			ID: primitive.NewObjectID(), Email: "member@example.com", OrgSlug: "feragame",
			RoleSlugs: []string{"administration"}, Status: "active", CreatedAt: now,
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/pv-recovery/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "member-session"})
	rec := httptest.NewRecorder()
	server.handleAdminStreamRoutes(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestHandleAdminOrgStreamListRendersInstances(t *testing.T) {
	server := newAdminOrgStreamServer(t)

	req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/pv-recovery/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()
	server.handleAdminStreamRoutes(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, org.SeedTruckID) {
		t.Fatalf("list must include seeded truck %s, got:\n%s", org.SeedTruckID, body)
	}
	wantHref := `href="/admin/streams/org/feragame/pv-recovery/` + org.SeedTruckID + `/"`
	if !strings.Contains(body, wantHref) {
		t.Fatalf("card DetailHref must be admin instance path %q, got:\n%s", wantHref, body)
	}
	if strings.Contains(body, "/my/streams/org-") {
		t.Fatalf("admin list must not link into /my/streams/org-…, got:\n%s", body)
	}
	if strings.Contains(body, "New instance") || strings.Contains(body, "data-start-stream-name") ||
		strings.Contains(body, "/instance/start") {
		t.Fatalf("admin list must not expose Start, got:\n%s", body)
	}
	if strings.Contains(body, "delete-workflow") || strings.Contains(body, "/delete") {
		t.Fatalf("admin list must not expose Formata delete, got:\n%s", body)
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
	if !strings.Contains(body, "View preview") {
		t.Fatalf("admin list must show View preview, got:\n%s", body)
	}
	if !strings.Contains(body, `id="stream-preview-dialog"`) {
		t.Fatalf("admin list must include stream-preview-dialog, got:\n%s", body)
	}
	wantPreviewSrc := `src="` + org.AppOrgPreviewPath("pv-recovery") + `"`
	if !strings.Contains(body, wantPreviewSrc) || !strings.Contains(body, "<iframe") {
		t.Fatalf("admin list preview must iframe %s, got:\n%s", wantPreviewSrc, body)
	}
	assertNoOrgScopeCookie(t, rec)
}

func TestHandleAdminOrgStreamListUnknownNotFound(t *testing.T) {
	server := newAdminOrgStreamServer(t)

	req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/missing-org/pv-recovery/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()
	server.handleAdminStreamRoutes(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown org status = %d, want 404", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/missing-stream/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec = httptest.NewRecorder()
	server.handleAdminStreamRoutes(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown stream status = %d, want 404", rec.Code)
	}
}

func TestHandleAdminOrgStreamInstanceReadOnly(t *testing.T) {
	server := newAdminOrgStreamServer(t)

	path := "/admin/streams/org/feragame/pv-recovery/" + org.SeedTruckID + "/"
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()
	server.handleAdminStreamRoutes(rec, req)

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
	if strings.Contains(body, "/my/streams/org-") {
		t.Fatalf("detail must not link into /my/streams/org-…, got:\n%s", body)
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
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()
	server.handleAdminStreamRoutes(rec, req)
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
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
		rec := httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s status = %d, want 404 or 405", tc.method, tc.path, rec.Code)
		}
	}
}

func TestAdminOrgStreamMuxDeepLinks(t *testing.T) {
	// Cold-open UAT: resolve ADR-0017 Org admin URLs via the real mux (no catalog click).
	server := newAdminOrgStreamServer(t)
	mux := server.newMux()
	listPath := adminOrgStreamPath("feragame", "pv-recovery")
	instancePath := adminOrgStreamInstancePath("feragame", "pv-recovery", org.SeedTruckID)

	t.Run("list", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, listPath, nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, org.SeedTruckID) {
			t.Fatalf("list missing seeded truck, got:\n%s", body)
		}
		wantHref := `href="` + instancePath + `"`
		if !strings.Contains(body, wantHref) {
			t.Fatalf("list must link admin instance %q, got:\n%s", wantHref, body)
		}
	})

	t.Run("instance", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, instancePath, nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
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
		if strings.Contains(body, "/my/streams/org-") || strings.Contains(body, `href="/app/`) {
			t.Fatalf("instance must stay under admin Org paths, got:\n%s", body)
		}
	})
}

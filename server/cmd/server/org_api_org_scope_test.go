package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestOrgAPIPlatformAdminRequiresOrgQuery(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	server := &Server{
		store:       taxonomy.NewMemoryStore(),
		enforceAuth: true,
		now:         func() time.Time { return time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC) },
	}
	seedOrgDemo(t, server)
	server.orgAuthorizer = org.AllowAllAuthorizer{}

	req := httptest.NewRequest(http.MethodGet, "/api/org/timeline?stream=pv-recovery", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()
	server.orgAPI().ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d body=%s, want 403", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "organization required") {
		t.Fatalf("body = %q, want organization required", rec.Body.String())
	}
	assertNoOrgScopeCookie(t, rec)
}

func TestOrgAPIPlatformAdminOrgQueryLoadsOrg(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	server := &Server{
		store:       taxonomy.NewMemoryStore(),
		enforceAuth: true,
		now:         func() time.Time { return time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC) },
	}
	seedOrgDemo(t, server)
	server.orgAuthorizer = org.AllowAllAuthorizer{}

	req := httptest.NewRequest(http.MethodGet, "/api/org/timeline?org=feragame&stream=pv-recovery", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()
	server.orgAPI().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"stream":"pv-recovery"`) {
		t.Fatalf("timeline must load feragame stream, got:\n%s", body)
	}
	assertNoOrgScopeCookie(t, rec)
}

func TestOrgAPIAffiliateKeepsSessionOrgIgnoresMismatch(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	sessionID := "affiliate-org-scope"
	server := &Server{
		identity: testIdentityForSessions(now, map[string]AccountUser{
			sessionID: {
				ID:             primitive.NewObjectID(),
				IdentityUserID: "user-aff",
				Email:          "op@example.com",
				OrgSlug:        "feragame",
				RoleSlugs:      []string{"administration"},
				Status:         "active",
				EmailVerified:  true,
			},
		}),
		store:       taxonomy.NewMemoryStore(),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	seedOrgDemo(t, server)
	server.orgAuthorizer = org.AllowAllAuthorizer{}

	req := httptest.NewRequest(http.MethodGet, "/api/org/timeline?stream=pv-recovery", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	server.orgAPI().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("session org status = %d body=%s", rec.Code, rec.Body.String())
	}

	// Mismatch must not switch org (ignore client org → still feragame).
	req = httptest.NewRequest(http.MethodGet, "/api/org/timeline?org=other-org&stream=pv-recovery", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec = httptest.NewRecorder()
	server.orgAPI().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("mismatch status = %d body=%s (want session org, not cross-org 404)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"stream":"pv-recovery"`) {
		t.Fatalf("mismatch must keep session org timeline, got:\n%s", rec.Body.String())
	}
	assertNoOrgScopeCookie(t, rec)
}

func assertNoOrgScopeCookie(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == "attesta_org_scope" {
			t.Fatalf("must not set attesta_org_scope cookie, got %#v", c)
		}
	}
	for _, h := range rec.Header().Values("Set-Cookie") {
		if strings.Contains(h, "attesta_org_scope") {
			t.Fatalf("must not set attesta_org_scope, Set-Cookie=%q", h)
		}
	}
}

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

// Signing in and the rows behind it: more than one area.

func TestHandleHomeRedirectsToLoginWhenUnauthenticated(t *testing.T) {
	server := &testServer{
		store: taxonomy.NewMemoryStore(),
		site:  pagetest.SiteOf(testTemplates()),
	}
	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	location := rec.Header().Get("Location")
	if location != "/login?next=%2Fmy" {
		t.Fatalf("location = %q, want /login?next=%%2Fmy", location)
	}
}

func TestHandleHomeShowsAdminTopbarLinkForPlatformAdmin(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	server := &testServer{
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
	}

	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	adminLabel := loadTestCatalogs(t)[defaultLocale].T("chrome_admin")
	if !strings.Contains(body, `href="/admin"`) || !strings.Contains(body, adminLabel) {
		t.Fatalf("expected Admin link to /admin, got:\n%s", body)
	}
	if strings.Contains(body, `href="/admin/orgs"`) || strings.Contains(body, ">Orgs<") {
		t.Fatalf("legacy Orgs link still present")
	}
}

func TestEmailVerificationUnverifiedMyRedirectsToWaiting(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-unverified"
	identity := accesstest.PeopleAsGiven(now, map[string]access.User{
		sessionID: {
			IdentityUserID: "user-1",
			Email:          "unverified@example.com",
			Status:         "active",
			EmailVerified:  false,
		},
	})
	server := &testServer{
		identity:   identity,
		store:      taxonomy.NewMemoryStore(),
		site:       pagetest.SiteOf(testTemplates()),
		now:        func() time.Time { return now },
		authorizer: accesstest.Cerbos{},
	}

	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if loc := rec.Header().Get("Location"); loc != page.VerifyEmailPath {
		t.Fatalf("location = %q, want %s", loc, page.VerifyEmailPath)
	}
}

func TestNestedMyAddressesSendUnverifiedToVerify(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-nested-gate"
	unverified := access.User{
		IdentityUserID: "user-1",
		Email:          "waiting@example.com",
		Status:         "active",
		EmailVerified:  false,
	}
	server := &testServer{
		identity: accesstest.PeopleAsGiven(now, map[string]access.User{sessionID: unverified}),
		store:    taxonomy.NewMemoryStore(),
		site:     pagetest.SiteOf(testTemplates()),
		now:      func() time.Time { return now },
	}

	pageReq := httptest.NewRequest(http.MethodGet, "/my/streams/demo/", nil)
	pageReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	pageRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(pageRec, pageReq)
	if pageRec.Code != http.StatusSeeOther {
		t.Fatalf("stream page status = %d, want %d", pageRec.Code, http.StatusSeeOther)
	}
	if loc := pageRec.Header().Get("Location"); loc != page.VerifyEmailPath {
		t.Fatalf("stream page location = %q, want %s", loc, page.VerifyEmailPath)
	}

	postReq := httptest.NewRequest(http.MethodPost, "/my/leave-organization", nil)
	postReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	postRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusSeeOther {
		t.Fatalf("leave org status = %d, want %d", postRec.Code, http.StatusSeeOther)
	}
	if loc := postRec.Header().Get("Location"); loc != page.VerifyEmailPath {
		t.Fatalf("leave org location = %q, want %s", loc, page.VerifyEmailPath)
	}
}

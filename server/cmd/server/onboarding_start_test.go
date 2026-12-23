package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleOnboardingUnaffiliatedRendersHub(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-hub"
	user := access.User{
		IdentityUserID: "user-1",
		Email:          "newbie@example.com",
		Status:         "active",
	}
	server := &Server{
		identity:   accesstest.People(now, map[string]access.User{sessionID: user}),
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		testCatalogInHTML(t, "onboarding_title"),
		`href="/my/onboarding/join"`,
		`href="/my/onboarding/request-organization"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in onboarding hub, got:\n%s", want, body)
		}
	}
	for _, gone := range []string{
		testCatalogInHTML(t, "onboarding_pending_join_heading"),
		testCatalogInHTML(t, "onboarding_pending_org_heading"),
		`name="intent"`,
		"Back to streams",
	} {
		if strings.Contains(body, gone) {
			t.Fatalf("hub without pending must not contain %q, got:\n%s", gone, body)
		}
	}
}

func TestHandleOnboardingShowsEmailVerifiedNotice(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-verified-notice"
	user := access.User{
		IdentityUserID: "user-1",
		Email:          "newbie@example.com",
		Status:         "active",
	}
	cats := loadTestCatalogs(t)
	server := &Server{
		site:       testSite(t),
		identity:   accesstest.People(now, map[string]access.User{sessionID: user}),
		store:      taxonomy.NewMemoryStore(),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, page.OnboardingPath+"?notice=home_notice_email_verified", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	req.AddCookie(&http.Cookie{Name: localeCookie, Value: "en"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	verifiedMsg := loadTestCatalogs(t)["en"].T("home_notice_email_verified")
	titleEN := cats["en"].T("onboarding_title")
	for _, want := range []string{
		verifiedMsg,
		"confirmation-with-icon",
		titleEN,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in onboarding hub, got:\n%s", want, body)
		}
	}
	idxNotice := strings.Index(body, verifiedMsg)
	idxHeading := strings.Index(body, "<h1>"+titleEN+"</h1>")
	if idxNotice < 0 || idxHeading < 0 || idxNotice > idxHeading {
		t.Fatalf("verified notice must appear above onboarding title, notice=%d heading=%d", idxNotice, idxHeading)
	}
}

func TestHandleOnboardingAffiliatedRedirectsHome(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-affiliated"
	user := access.User{
		IdentityUserID: "user-2",
		Email:          "member@example.com",
		OrgSlug:        "acme",
		Status:         "active",
	}
	server := &Server{
		identity:   accesstest.People(now, map[string]access.User{sessionID: user}),
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if rec.Header().Get("Location") != "/my" {
		t.Fatalf("location = %q, want /my", rec.Header().Get("Location"))
	}
}

func TestHandleOnboardingHubEdgePaths(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-edges"
	user := access.User{
		IdentityUserID: "user-edges",
		Email:          "edges@example.com",
		Status:         "active",
	}
	server := &Server{
		identity:   accesstest.People(now, map[string]access.User{sessionID: user}),
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	t.Run("unknown route", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding/nope", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/my/onboarding", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("unsupported intent", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/my/onboarding", strings.NewReader("intent=noop"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("withdraw with nothing pending redirects", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/my/onboarding", strings.NewReader("intent=withdraw"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/my/onboarding" {
			t.Fatalf("status=%d loc=%q", rec.Code, rec.Header().Get("Location"))
		}
	})

	t.Run("pending join without org name falls back to slug", func(t *testing.T) {
		store := taxonomy.NewMemoryStore()
		requests := affiliation.NewMemoryStore()
		idp := accesstest.People(now, map[string]access.User{sessionID: user})
		idp.GetOrganizationBySlugFunc = func(_ context.Context, _ string) (*identity.Org, error) {
			return nil, identity.ErrNotFound
		}
		srv := &Server{
			identity:   idp,
			store:      store,
			site:       testSite(t),
			authorizer: accesstest.Cerbos{},
			now:        func() time.Time { return now },
		}
		srv.affiliation = testAffiliation(srv, requests)
		if _, err := requests.InsertJoinRequest(context.Background(), affiliation.JoinRequest{
			RequesterUserID: "user-edges",
			RequesterEmail:  "edges@example.com",
			OrgSlug:         "ghost-org",
			RoleSlugs:       []string{"viewer"},
			CreatedAt:       now,
			UpdatedAt:       now,
		}); err != nil {
			t.Fatalf("InsertJoinRequest: %v", err)
		}
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(srv).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "ghost-org") {
			t.Fatalf("expected slug fallback, got:\n%s", rec.Body.String())
		}
	})
}

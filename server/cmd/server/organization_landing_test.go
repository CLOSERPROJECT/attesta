package main

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleOrganizationRootRedirects(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

	t.Run("member to app home", func(t *testing.T) {
		sessionID := "session-org-root-member"
		account := access.User{
			IdentityUserID: "member-1",
			Email:          "member@example.com",
			OrgSlug:        "acme",
			RoleSlugs:      []string{"viewer"},
			Status:         "active",
		}
		sessions := map[string]access.User{sessionID: account}
		identity := accesstest.People(now, sessions)
		server := &Server{
			identity:   identity,
			store:      taxonomy.NewMemoryStore(),
			site:       testSite(t),
			authorizer: accesstest.Cerbos{},
			now:        func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, page.OrganizationPath(""), nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusSeeOther, rec.Body.String())
		}
		if loc := rec.Header().Get("Location"); loc != page.HomePath {
			t.Fatalf("location = %q, want %q", loc, page.HomePath)
		}
	})

	t.Run("org admin to profile", func(t *testing.T) {
		sessionID := "session-org-root-admin"
		account := access.User{
			IdentityUserID: "admin-1",
			Email:          "admin@example.com",
			OrgSlug:        "acme",
			RoleSlugs:      []string{"org-admin"},
			Status:         "active",
		}
		sessions := map[string]access.User{sessionID: account}
		identity := accesstest.People(now, sessions)
		server := &Server{
			identity: identity,
			store:    taxonomy.NewMemoryStore(),
			site:     testSite(t),
			authorizer: accesstest.Cerbos{
				Decide: func(user *access.User, resourceKind, _ string, _ map[string]interface{}, action string) (bool, error) {
					if resourceKind == "org_admin_console" && action == "access" {
						return true, nil
					}
					return accesstest.Cerbos{}.CanAccess(context.Background(), user, resourceKind, "", nil, action)
				},
			},
			now: func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, page.OrganizationPath(""), nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusSeeOther, rec.Body.String())
		}
		if loc := rec.Header().Get("Location"); loc != page.OrganizationPath("profile") {
			t.Fatalf("location = %q, want %q", loc, page.OrganizationPath("profile"))
		}
	})

	t.Run("unaffiliated to onboarding", func(t *testing.T) {
		sessionID := "session-org-root-unaffiliated"
		account := access.User{
			IdentityUserID: "user-1",
			Email:          "solo@example.com",
			Status:         "active",
		}
		sessions := map[string]access.User{sessionID: account}
		identity := accesstest.People(now, sessions)
		server := &Server{
			identity:   identity,
			store:      taxonomy.NewMemoryStore(),
			site:       testSite(t),
			authorizer: accesstest.Cerbos{},
			now:        func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, page.OrganizationPath(""), nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusSeeOther, rec.Body.String())
		}
		if loc := rec.Header().Get("Location"); loc != page.OnboardingPath {
			t.Fatalf("location = %q, want %q", loc, page.OnboardingPath)
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		sessionID := "session-org-root-post"
		account := access.User{
			IdentityUserID: "member-1",
			Email:          "member@example.com",
			OrgSlug:        "acme",
			Status:         "active",
		}
		sessions := map[string]access.User{sessionID: account}
		server := &Server{
			identity:   accesstest.People(now, sessions),
			store:      taxonomy.NewMemoryStore(),
			site:       testSite(t),
			authorizer: accesstest.Cerbos{},
			now:        func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, page.OrganizationPath(""), nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})
}

func TestHandleOrganizationRootCerbosErrorFallsThroughToHome(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-org-root-cerbos"
	account := access.User{
		IdentityUserID: "member-1",
		Email:          "member@example.com",
		OrgSlug:        "acme",
		RoleSlugs:      []string{"viewer"},
		Status:         "active",
	}
	server := &Server{
		identity: accesstest.People(now, map[string]access.User{sessionID: account}),
		store:    taxonomy.NewMemoryStore(),
		site:     testSite(t),
		authorizer: accesstest.Cerbos{
			Decide: func(user *access.User, resourceKind, _ string, _ map[string]interface{}, action string) (bool, error) {
				if resourceKind == "org_admin_console" {
					return false, errors.New("cerbos down")
				}
				return accesstest.Cerbos{}.CanAccess(context.Background(), user, resourceKind, "", nil, action)
			},
		},
		now: func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodGet, page.OrganizationPath(""), nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != page.HomePath {
		t.Fatalf("status=%d loc=%q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestHandleOrganizationRootUnauthenticated(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	server := &Server{
		identity:   accesstest.People(now, map[string]access.User{}),
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodGet, page.OrganizationPath(""), nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther && rec.Code != http.StatusUnauthorized && rec.Code != http.StatusFound {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestHandleOrganizationRootUnauth(t *testing.T) {
	server := &Server{
		identity:   &identitytest.Store{},
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        time.Now,
	}
	req := httptest.NewRequest(http.MethodGet, page.OrganizationPath(""), nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther && rec.Code != http.StatusUnauthorized && rec.Code != http.StatusFound {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestLogCapabilityCheckError(t *testing.T) {
	originalWriter := log.Writer()
	originalFlags := log.Flags()
	log.SetFlags(0)
	defer log.SetOutput(originalWriter)
	defer log.SetFlags(originalFlags)

	var output bytes.Buffer
	log.SetOutput(&output)

	logCapabilityCheckError(nil, "ignored")
	if output.Len() != 0 {
		t.Fatalf("expected no log output for nil error, got %q", output.String())
	}

	logCapabilityCheckError(errors.New("boom"), "capability %s", "check")
	if !strings.Contains(output.String(), "capability check: boom") {
		t.Fatalf("log output = %q, want capability check: boom", output.String())
	}
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	logs := &bytes.Buffer{}
	previous := log.Writer()
	log.SetOutput(logs)
	t.Cleanup(func() { log.SetOutput(previous) })
	return logs
}

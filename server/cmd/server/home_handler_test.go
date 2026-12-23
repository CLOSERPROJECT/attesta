package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandlePublicHomeShowsDashboardWhenLoggedIn(t *testing.T) {
	now := time.Date(2026, 7, 23, 12, 0, 0, 0, time.UTC)
	server := &testServer{
		store: taxonomy.NewMemoryStore(),
		site:  testSite(t),
		identity: &identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				if sessionSecret != "session-public-home" {
					return identity.Session{}, identity.ErrUnauthorized
				}
				return identitytest.Session(sessionSecret, "user-1", now.Add(24*time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "user-1", Email: "user@example.com", Status: "active"}, nil
			},
		},
		now: func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-public-home"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `account-menu`) {
		t.Fatalf("expected account menu when logged in, got %q", body)
	}
	if !strings.Contains(body, `href="/my"`) || !strings.Contains(body, "Dashboard") {
		t.Fatalf("expected Dashboard when logged in, got %q", body)
	}
	if strings.Contains(body, `class="public-home-header"`) {
		t.Fatalf("expected no marketing header when logged in, got %q", body)
	}
	if strings.Contains(body, `class="public-home-signin`) {
		t.Fatalf("expected no landing Sign In chrome when logged in, got %q", body)
	}
	if !strings.Contains(body, `class="topbar`) {
		t.Fatalf("expected shared topbar when logged in, got %q", body)
	}
	if strings.Contains(body, `href="/login"`) {
		t.Fatalf("expected no topbar Login link when logged in, got %q", body)
	}
}

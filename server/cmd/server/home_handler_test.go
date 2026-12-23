package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandlePublicHomeIsBlankAndPublic(t *testing.T) {
	server := &Server{
		store:    taxonomy.NewMemoryStore(),
		identity: &identitytest.Store{},
		site:     testSite(t),
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Fatalf("unexpected redirect to %q", loc)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `class="topbar`) {
		t.Fatalf("expected shared topbar on public home, got %q", body)
	}
	if !strings.Contains(body, `id="theme-toggle"`) {
		t.Fatalf("expected theme toggle on public home, got %q", body)
	}
	if !strings.Contains(body, `href="/login"`) {
		t.Fatalf("expected Login link on public home, got %q", body)
	}
	if !strings.Contains(body, `btn btn-ghost btn-lg nav-action`) {
		t.Fatalf("expected shared topbar Login control on public home, got %q", body)
	}
	if !strings.Contains(body, `d="M15 12H3"`) {
		t.Fatalf("expected login icon in topbar on public home, got %q", body)
	}
	loginLabel := loadTestCatalogs(t)[defaultLocale].T("chrome_login_nav")
	if !strings.Contains(body, loginLabel) {
		t.Fatalf("expected %q label on public home, got %q", loginLabel, body)
	}
	if strings.Contains(body, `class="public-home-header"`) {
		t.Fatalf("expected no marketing header on public home, got %q", body)
	}
	if strings.Contains(body, `class="public-home-signin`) {
		t.Fatalf("expected no landing Sign In chrome on public home, got %q", body)
	}
	if !strings.Contains(body, `class="site-footer"`) {
		t.Fatalf("expected shared site-footer on public home, got %q", body)
	}
	if !strings.Contains(body, `class="public-home"`) {
		t.Fatalf("expected public landing markup, got %q", body)
	}
	if !strings.Contains(body, testCatalogT(t, "public_marketing_hero_title")) {
		t.Fatalf("expected landing hero copy, got %q", body)
	}
	if strings.Contains(body, `account-trigger`) || strings.Contains(body, `Signed in as`) {
		t.Fatalf("expected no logged-in account chrome on public home, got %q", body)
	}
	if strings.Contains(body, `>Dashboard</a>`) {
		t.Fatalf("expected no Dashboard link when logged out, got %q", body)
	}
	if !strings.Contains(body, `class="site-footer-legal"`) {
		t.Fatalf("expected legal prose slot in site footer, got %q", body)
	}
	footerChrome := loadTestCatalogs(t)[defaultLocale]
	if !strings.Contains(body, footerChrome.T("site_footer_copyright")) {
		t.Fatalf("expected AGPL legal copy in site footer, got %q", body)
	}
	if !strings.Contains(body, "101161109") {
		t.Fatalf("expected CLOSER funding copy in site footer, got %q", body)
	}
	if !strings.Contains(body, "101228240") {
		t.Fatalf("expected Even Closer funding copy in site footer, got %q", body)
	}
	if strings.Contains(body, `class="site-footer-heading"`) {
		t.Fatalf("expected parked footer nav columns not rendered, got %q", body)
	}
	if strings.Contains(body, `>Platform</p>`) {
		t.Fatalf("expected Platform footer heading not rendered, got %q", body)
	}
	if err := parseTestTemplates(t).ExecuteTemplate(io.Discard, "public_home_footer_nav", nil); err != nil {
		t.Fatalf("expected parked template define public_home_footer_nav: %v", err)
	}
}

func TestHandlePublicHomeShowsDashboardWhenLoggedIn(t *testing.T) {
	now := time.Date(2026, 7, 23, 12, 0, 0, 0, time.UTC)
	server := &Server{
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

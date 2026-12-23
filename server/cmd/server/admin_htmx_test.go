package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
)

func TestHandleAdminCategoriesHTMXReturnsAdminConsole(t *testing.T) {
	store := taxonomy.NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newCategoriesAdminServer(t, store)

	req := httptest.NewRequest(http.MethodGet, "/admin/categories", nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Target", "admin-console")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `id="admin-console"`) {
		t.Fatalf("expected admin-console fragment, got: %s", body)
	}
	if strings.Contains(body, `class="topbar"`) || strings.Contains(body, "<html") {
		t.Fatalf("HTMX soft-nav must not include layout, got: %s", body)
	}
	for _, want := range []string{
		`hx-get="/admin/organizations"`,
		`hx-get="/admin/stages"`,
		`hx-target="#admin-console"`,
		testCatalogT(t, "platform_admin_categories_lead"),
		"Supply Chain",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in categories console, got: %s", want, body)
		}
	}
}

func TestHandleAdminOrgsHTMXSearchStillReturnsResults(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity:   &identitytest.Store{},
		site:       pagetest.SiteOf(testTemplates()),
		now:        func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/organizations?q=acme", nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Target", "platform-admin-results")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "PLATFORM_ADMIN_RESULTS") {
		t.Fatalf("expected results partial, got: %s", body)
	}
	if strings.Contains(body, "ADMIN_CONSOLE") || strings.Contains(body, `id="admin-console"`) {
		t.Fatalf("search HTMX must not return admin_console, got: %s", body)
	}
}

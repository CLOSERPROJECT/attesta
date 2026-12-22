package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestServerMuxMountsPlatformAdminRoutes(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	server := &Server{
		store:       taxonomy.NewMemoryStore(),
		site:        pagetest.SiteOf(testTemplates()),
		enforceAuth: true,
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/organizations", nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if rec.Header().Get("Location") != "/login?next=%2Fadmin%2Forganizations" {
		t.Fatalf("location = %q", rec.Header().Get("Location"))
	}
}

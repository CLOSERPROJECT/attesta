package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestOrgEventsRouteRequiresAuthentication(t *testing.T) {
	server := &testServer{
		store: taxonomy.NewMemoryStore(),
		site:  pagetest.SiteOf(testTemplates()),
	}
	req := httptest.NewRequest(http.MethodGet, "/api/org/events?stream=pv-recovery", nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body=%s, want 401", rec.Code, rec.Body.String())
	}
}

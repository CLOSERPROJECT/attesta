package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/iotest"

	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestAdminCategoriesParseFormErrors(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	server := &adminTestArea{store: taxonomy.NewMemoryStore(), site: consoleSite(t), authorizer: accesstest.Cerbos{}}
	for _, address := range []string{"/admin/categories", "/admin/categories/acme/subcategories"} {
		req := httptest.NewRequest(http.MethodPost, address, iotest.ErrReader(errors.New("boom body")))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status=%d", address, rec.Code)
		}
	}
}

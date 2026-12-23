package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func TestLegacyAdminOrgsPathGone(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	server := &testServer{
		authorizer: accesstest.Cerbos{},
		identity:   &identitytest.Store{},
		site:       pagetest.SiteOf(testTemplates()),
		now:        func() time.Time { return now },
	}

	for _, path := range []string{"/admin/orgs", "/admin/orgs/", "/admin/orgs/logo/x"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d, want 404", path, rec.Code)
		}
	}
}

func TestPlatformAdminReadsALogoAtTheAddressOfTheConsole(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	server := &testServer{
		authorizer: accesstest.Cerbos{},
		identity: &identitytest.Store{
			GetOrganizationLogoFunc: func(_ context.Context, fileID string) (identity.File, error) {
				if fileID != "logo-1" {
					return identity.File{}, identity.ErrNotFound
				}
				return identity.File{ID: "logo-1", Filename: "logo.png", ContentType: "image/png", Data: []byte("PNG")}, nil
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/organizations/logo/logo-1", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("content-type = %q", rec.Header().Get("Content-Type"))
	}
	if rec.Body.String() != "PNG" {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

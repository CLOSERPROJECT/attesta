package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
)

func TestHandlePlatformAdminLogoAdditionalBranches(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	now := time.Now().UTC()

	t.Run("method not allowed", func(t *testing.T) {
		server := &organizationTestArea{
			authorizer: accesstest.Cerbos{},
			identity:   &identitytest.Store{},
			now:        func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, "/admin/organizations/logo/logo-1", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		server.ServeHTTP(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})

	t.Run("missing logo id returns not found", func(t *testing.T) {
		server := &organizationTestArea{
			authorizer: accesstest.Cerbos{},
			identity:   &identitytest.Store{},
			now:        func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, "/admin/organizations/logo/", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		server.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("logo lookup failures return not found", func(t *testing.T) {
		server := &organizationTestArea{
			authorizer: accesstest.Cerbos{},
			identity: &identitytest.Store{
				GetOrganizationLogoFunc: func(ctx context.Context, logoID string) (identity.File, error) {
					return identity.File{}, errors.New("boom")
				},
			},
			now: func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, "/admin/organizations/logo/logo-1", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		server.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("missing content type falls back to octet stream", func(t *testing.T) {
		server := &organizationTestArea{
			authorizer: accesstest.Cerbos{},
			identity: &identitytest.Store{
				GetOrganizationLogoFunc: func(ctx context.Context, logoID string) (identity.File, error) {
					return identity.File{Filename: "logo.svg", Data: []byte("svg")}, nil
				},
			},
			now: func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, "/admin/organizations/logo/logo-1", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		server.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if rec.Header().Get("Content-Type") != "application/octet-stream" {
			t.Fatalf("content type = %q", rec.Header().Get("Content-Type"))
		}
	})

	t.Run("non platform admin is forbidden", func(t *testing.T) {
		user := access.User{
			Email:     "member@example.com",
			RoleSlugs: []string{"org-admin"},
			OrgSlug:   "acme",
			Status:    "active",
		}
		server := &organizationTestArea{
			authorizer: accesstest.Cerbos{},
			identity:   accesstest.People(now, map[string]access.User{"session-member": user}),
			now:        func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, "/admin/organizations/logo/logo-1", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-member"})
		rec := httptest.NewRecorder()

		server.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
		}
	})
}

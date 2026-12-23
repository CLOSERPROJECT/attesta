package organization

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
)

func TestHandleOrganizationLogo(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		server := &testArea{
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					if slug != "acme" {
						t.Fatalf("slug = %q, want acme", slug)
					}
					return &identity.Org{Slug: "acme", LogoFileID: "logo-1"}, nil
				},
				GetOrganizationLogoFunc: func(ctx context.Context, fileID string) (identity.File, error) {
					if fileID != "logo-1" {
						t.Fatalf("fileID = %q, want logo-1", fileID)
					}
					return identity.File{
						ID:          "logo-1",
						Filename:    "logo.png",
						ContentType: "image/png",
						Data:        []byte{0x89, 'P', 'N', 'G'},
					}, nil
				},
			},
		}

		req := httptest.NewRequest(http.MethodGet, "/organization/logo/acme", nil)
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if got := rec.Header().Get("Content-Type"); got != "image/png" {
			t.Fatalf("content-type = %q, want image/png", got)
		}
		if body := rec.Body.Bytes(); len(body) == 0 {
			t.Fatal("expected logo body")
		}
	})

	t.Run("public without session when auth enforced", func(t *testing.T) {
		server := &testArea{
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					return &identity.Org{Slug: slug, LogoFileID: "logo-1"}, nil
				},
				GetOrganizationLogoFunc: func(ctx context.Context, fileID string) (identity.File, error) {
					return identity.File{
						ID:          "logo-1",
						Filename:    "logo.png",
						ContentType: "image/png",
						Data:        []byte{0x89, 'P', 'N', 'G'},
					}, nil
				},
			},
		}

		req := httptest.NewRequest(http.MethodGet, "/organization/logo/acme", nil)
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if loc := rec.Header().Get("Location"); loc != "" {
			t.Fatalf("unexpected redirect to %q", loc)
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		server := &testArea{}
		req := httptest.NewRequest(http.MethodPost, "/organization/logo/acme", nil)
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})

	t.Run("not found when org has no logo", func(t *testing.T) {
		server := &testArea{
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					return &identity.Org{Slug: slug}, nil
				},
			},
		}
		req := httptest.NewRequest(http.MethodGet, "/organization/logo/acme", nil)
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("not found when logo download fails", func(t *testing.T) {
		server := &testArea{
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					return &identity.Org{Slug: slug, LogoFileID: "logo-1"}, nil
				},
				GetOrganizationLogoFunc: func(ctx context.Context, fileID string) (identity.File, error) {
					return identity.File{}, identity.ErrNotFound
				},
			},
		}
		req := httptest.NewRequest(http.MethodGet, "/organization/logo/acme", nil)
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})
}

func TestPublicLogoOfNoOrganizationIsNotFound(t *testing.T) {
	server := &testArea{identity: &identitytest.Store{
		GetOrganizationBySlugFunc: func(context.Context, string) (*identity.Org, error) {
			t.Fatal("no Organization was named")
			return nil, nil
		},
	}}
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/organization/logo/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

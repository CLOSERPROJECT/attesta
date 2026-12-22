package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func TestLoadOrgAdminStateErrorBranches(t *testing.T) {
	adminOrgID := stableOrgObjectID("acme")
	admin := &AccountUser{
		IdentityUserID: "owner",
		Email:          "owner@example.com",
		OrgID:          &adminOrgID,
		OrgSlug:        "acme",
		RoleSlugs:      []string{"org-admin"},
		Status:         "active",
	}

	t.Run("identity missing", func(t *testing.T) {
		server := &Server{}
		if _, _, _, _, err := server.loadOrgAdminState(t.Context(), admin, "acme"); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("loadOrgAdminState error = %v, want %v", err, identity.ErrNotFound)
		}
	})

	t.Run("organization missing", func(t *testing.T) {
		server := &Server{
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					return nil, identity.ErrNotFound
				},
			},
		}
		if _, _, _, _, err := server.loadOrgAdminState(t.Context(), admin, "acme"); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("loadOrgAdminState error = %v, want %v", err, identity.ErrNotFound)
		}
	})

	t.Run("list users error", func(t *testing.T) {
		boom := errors.New("boom")
		server := &Server{
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					return &identity.Org{ID: "team-1", Slug: "acme", Name: "Acme"}, nil
				},
				ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
					return nil, boom
				},
			},
		}
		if _, _, _, _, err := server.loadOrgAdminState(t.Context(), admin, "acme"); !errors.Is(err, boom) {
			t.Fatalf("loadOrgAdminState error = %v, want %v", err, boom)
		}
	})
}

func TestRenderOrgAdminWithErrorsBranches(t *testing.T) {
	now := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	adminOrgID := stableOrgObjectID("acme")
	admin := &AccountUser{
		IdentityUserID: "owner",
		Email:          "owner@example.com",
		OrgID:          &adminOrgID,
		OrgSlug:        "acme",
		RoleSlugs:      []string{"org-admin"},
		Status:         "active",
	}

	t.Run("organization not found returns 404", func(t *testing.T) {
		server := &Server{
			site: pagetest.SiteOf(testTemplates()),
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					return nil, identity.ErrNotFound
				},
			},
			now: func() time.Time { return now },
		}
		rec := httptest.NewRecorder()

		server.affiliation = testAffiliation(server, affiliation.NewMemoryStore())
		server.renderOrgAdminWithErrors(rec, nil, admin, "acme", "", OrgAdminErrors{})

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("loaded state renders org admin page", func(t *testing.T) {
		server := &Server{
			site: pagetest.SiteOf(testTemplates()),
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					return &identity.Org{
						ID:   "team-1",
						Slug: "acme",
						Name: "Acme",
						Roles: []identity.Role{
							{Slug: "qa-reviewer", Name: "QA Reviewer", Color: "#123", Border: "#456"},
						},
					}, nil
				},
				ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
					return []identity.User{{ID: "user-1", Email: "member@example.com", OrgSlug: "acme", RoleSlugs: []string{"qa-reviewer"}, Status: "active"}}, nil
				},
				ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
					return []identity.Membership{{Email: "invitee@example.com", Confirmed: false, InvitedAt: now}}, nil
				},
			},
			now: func() time.Time { return now },
		}
		rec := httptest.NewRecorder()

		server.affiliation = testAffiliation(server, affiliation.NewMemoryStore())
		server.renderOrgAdminWithErrors(rec, nil, admin, "acme", "/invite/token", OrgAdminErrors{Users: " user error "})

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "ORG_ADMIN acme") || !strings.Contains(body, "/invite/token") || !strings.Contains(body, "user error") {
			t.Fatalf("body = %q", body)
		}
	})

	t.Run("platform admin is hidden from organization users", func(t *testing.T) {
		t.Setenv("ADMIN_EMAIL", "platform@example.com")
		t.Setenv("ADMIN_PASSWORD", "secret-password")

		server := &Server{
			site: pagetest.SiteOf(testTemplates()),
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					return &identity.Org{
						ID:   "team-1",
						Slug: "acme",
						Name: "Acme",
						Roles: []identity.Role{
							{Slug: "qa-reviewer", Name: "QA Reviewer", Color: "#123", Border: "#456"},
						},
					}, nil
				},
				ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
					return []identity.User{
						{ID: "user-1", Email: "member@example.com", OrgSlug: "acme", RoleSlugs: []string{"qa-reviewer"}, Status: "active"},
						{ID: "user-2", Email: "platform@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"},
					}, nil
				},
				ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
					return nil, nil
				},
			},
			now: func() time.Time { return now },
		}
		rec := httptest.NewRecorder()

		server.affiliation = testAffiliation(server, affiliation.NewMemoryStore())
		server.renderOrgAdminWithErrors(rec, nil, admin, "acme", "", OrgAdminErrors{})

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "USERS 1") {
			t.Fatalf("expected filtered user count, got %q", body)
		}
	})

	t.Run("template error returns 500", func(t *testing.T) {
		server := &Server{
			site: pagetest.SiteOf(`{{define "org_admin.html"}}{{template "missing" .}}{{end}}`),
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					return &identity.Org{ID: "team-1", Slug: "acme", Name: "Acme"}, nil
				},
				ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
					return nil, nil
				},
				ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
					return nil, nil
				},
			},
			now: func() time.Time { return now },
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/my/organization/profile", nil)

		server.affiliation = testAffiliation(server, affiliation.NewMemoryStore())
		server.renderOrgAdminWithErrors(rec, req, admin, "acme", "", OrgAdminErrors{})

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
	})
}

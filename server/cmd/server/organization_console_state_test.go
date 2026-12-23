package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestLoadOrgAdminStateErrorBranches(t *testing.T) {
	admin := &access.User{
		IdentityUserID: "owner",
		Email:          "owner@example.com",
		OrgSlug:        "acme",
		RoleSlugs:      []string{"org-admin"},
		Status:         "active",
	}

	t.Run("organization missing", func(t *testing.T) {
		server := &Server{
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					return nil, identity.ErrNotFound
				},
			},
		}
		if _, _, _, _, err := server.organizationPages().loadOrgAdminState(t.Context(), admin, "acme"); !errors.Is(err, identity.ErrNotFound) {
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
		if _, _, _, _, err := server.organizationPages().loadOrgAdminState(t.Context(), admin, "acme"); !errors.Is(err, boom) {
			t.Fatalf("loadOrgAdminState error = %v, want %v", err, boom)
		}
	})
}

func TestLoadOrgAdminStateIdentityFallbacks(t *testing.T) {
	now := time.Now().UTC()
	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: &identitytest.Store{
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				return &identity.Org{
					ID:   "team-1",
					Slug: "acme-org",
					Name: "Acme Org",
					Roles: []identity.Role{
						{Slug: "qa-reviewer", Name: "QA Reviewer", Color: "#123", Border: "#456"},
					},
				}, nil
			},
			ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
				return []identity.User{{ID: "user-1", Email: "member@example.com", OrgSlug: "acme-org", RoleSlugs: []string{"qa-reviewer"}, Status: "active"}}, nil
			},
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
				return nil, errors.New("boom")
			},
		},
		now: func() time.Time { return now },
	}
	admin := &access.User{IdentityUserID: "owner", Email: "owner@example.com", OrgSlug: "acme-org", RoleSlugs: []string{"org-admin"}, Status: "active"}
	gotOrg, roles, users, invites, err := server.organizationPages().loadOrgAdminState(t.Context(), admin, "acme-org")
	if err != nil {
		t.Fatalf("loadOrgAdminState error: %v", err)
	}
	if gotOrg.Slug != "acme-org" || len(roles) != 1 || len(users) != 1 || invites != nil {
		t.Fatalf("state = %#v %#v %#v %#v", gotOrg, roles, users, invites)
	}
}

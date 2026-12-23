package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleOrgAdminRolesWithIdentity(t *testing.T) {
	now := time.Now().UTC()
	org := identity.Org{
		ID:    "team-1",
		Slug:  "acme",
		Name:  "Acme Org",
		Roles: []identity.Role{{Slug: "qa-reviewer", Name: "QA Reviewer"}},
	}
	var updateSessionSecret string
	var updatedRoles []identity.Role

	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: &identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "user-1", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{
					ID:         "user-1",
					Email:      "owner@example.com",
					OrgSlug:    "acme",
					OrgName:    "Acme Org",
					IsOrgAdmin: true,
					Status:     "active",
				}, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				current := org
				return &current, nil
			},
			UpdateOrganizationFunc: func(ctx context.Context, sessionSecret, currentSlug, name, logoFileID string, roles []identity.Role) (identity.Org, error) {
				updateSessionSecret = sessionSecret
				updatedRoles = append([]identity.Role(nil), roles...)
				org.Roles = append([]identity.Role(nil), roles...)
				return org, nil
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "/my/organization/roles", strings.NewReader("name=Approver&palette=blue"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if updateSessionSecret != "session-1" {
		t.Fatalf("session secret = %q", updateSessionSecret)
	}
	if len(updatedRoles) != 2 || updatedRoles[1].Slug != "approver" || updatedRoles[1].Palette != "blue" {
		t.Fatalf("updated roles = %#v", updatedRoles)
	}
}

func TestHandleOrgAdminRolesSlugifiesAndTruncatesName(t *testing.T) {
	now := time.Now().UTC()
	org := identity.Org{
		ID:   "team-1",
		Slug: "acme",
		Name: "Acme Org",
	}
	var updatedRoles []identity.Role

	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: &identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "user-1", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"}, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				current := org
				return &current, nil
			},
			UpdateOrganizationFunc: func(ctx context.Context, sessionSecret, currentSlug, name, logoFileID string, roles []identity.Role) (identity.Org, error) {
				updatedRoles = append([]identity.Role(nil), roles...)
				org.Roles = append([]identity.Role(nil), roles...)
				return org, nil
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "/my/organization/roles", strings.NewReader("name=QA+Reviewer!!!1234567890123456789012345678901234567890&palette=blue"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if len(updatedRoles) != 1 || updatedRoles[0].Slug != "qareviewer1234567890123456789012345" {
		t.Fatalf("updated roles = %#v", updatedRoles)
	}
}

func TestHandleOrgAdminRolesIdentityErrors(t *testing.T) {
	now := time.Now().UTC()
	newServer := func(org identity.Org, updateErr error) *Server {
		return &Server{
			authorizer: accesstest.Cerbos{},
			store:      taxonomy.NewMemoryStore(),
			identity: &identitytest.Store{
				GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
					return identitytest.Session(sessionSecret, "user-1", now.Add(time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return identity.User{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"}, nil
				},
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					current := org
					return &current, nil
				},
				UpdateOrganizationFunc: func(ctx context.Context, sessionSecret, currentSlug, name, logoFileID string, roles []identity.Role) (identity.Org, error) {
					if updateErr != nil {
						return identity.Org{}, updateErr
					}
					current := org
					current.Roles = roles
					return current, nil
				},
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
	}

	reqDup := httptest.NewRequest(http.MethodPost, "/my/organization/roles", strings.NewReader("name=QA+Reviewer&palette=blue"))
	reqDup.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqDup.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	recDup := httptest.NewRecorder()
	testMux(newServer(identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org", Roles: []identity.Role{{Slug: "qa-reviewer", Name: "QA Reviewer"}}}, nil)).ServeHTTP(recDup, reqDup)
	if recDup.Code != http.StatusOK || !strings.Contains(recDup.Body.String(), oaErrorRoleSlugExists) {
		t.Fatalf("duplicate role response = %d %q", recDup.Code, recDup.Body.String())
	}

	reqFail := httptest.NewRequest(http.MethodPost, "/my/organization/roles", strings.NewReader("name=Approver&palette=blue"))
	reqFail.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqFail.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	recFail := httptest.NewRecorder()
	testMux(newServer(identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"}, errors.New("boom"))).ServeHTTP(recFail, reqFail)
	if recFail.Code != http.StatusOK || !strings.Contains(recFail.Body.String(), oaErrorRoleCreateFailed) {
		t.Fatalf("failed role response = %d %q", recFail.Code, recFail.Body.String())
	}
}

func TestHandleOrgAdminRolesIdentityAdditionalBranches(t *testing.T) {
	now := time.Now().UTC()
	baseServer := func(user identity.User, org *identity.Org, updateErr error) *Server {
		return &Server{
			authorizer: accesstest.Cerbos{},
			store:      taxonomy.NewMemoryStore(),
			identity: &identitytest.Store{
				GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
					return identitytest.Session(sessionSecret, "user-1", now.Add(time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return user, nil
				},
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					if org == nil {
						return nil, identity.ErrNotFound
					}
					current := *org
					return &current, nil
				},
				UpdateOrganizationFunc: func(ctx context.Context, sessionSecret, currentSlug, name, logoFileID string, roles []identity.Role) (identity.Org, error) {
					if updateErr != nil {
						return identity.Org{}, updateErr
					}
					current := *org
					current.Roles = roles
					return current, nil
				},
				ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) { return nil, nil },
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
	}

	t.Run("get renders org admin", func(t *testing.T) {
		server := baseServer(
			identity.User{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"},
			&identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"},
			nil,
		)
		req := httptest.NewRequest(http.MethodGet, "/my/organization/roles", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ORG_ADMIN acme") {
			t.Fatalf("response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("no organization context", func(t *testing.T) {
		server := baseServer(
			identity.User{ID: "user-1", Email: "owner@example.com", IsOrgAdmin: true, Status: "active"},
			nil,
			nil,
		)
		req := httptest.NewRequest(http.MethodPost, "/my/organization/roles", strings.NewReader("name=Approver"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != page.OnboardingPath {
			t.Fatalf("response = %d %q", rec.Code, rec.Header().Get("Location"))
		}
	})

	t.Run("missing name and missing org", func(t *testing.T) {
		server := baseServer(
			identity.User{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"},
			&identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"},
			nil,
		)
		req := httptest.NewRequest(http.MethodPost, "/my/organization/roles", strings.NewReader("palette=blue"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorRoleNameRequired) {
			t.Fatalf("response = %d %q", rec.Code, rec.Body.String())
		}

		notFound := baseServer(
			identity.User{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"},
			nil,
			nil,
		)
		req2 := httptest.NewRequest(http.MethodPost, "/my/organization/roles", strings.NewReader("name=Approver"))
		req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req2.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec2 := httptest.NewRecorder()
		testMux(notFound).ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec2.Code, http.StatusNotFound)
		}
	})

	t.Run("invalid role name", func(t *testing.T) {
		server := baseServer(
			identity.User{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"},
			&identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"},
			nil,
		)
		req := httptest.NewRequest(http.MethodPost, "/my/organization/roles", strings.NewReader("name=%21%21%21&palette=blue"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorRoleNameInvalid) {
			t.Fatalf("response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing palette derives default style", func(t *testing.T) {
		org := &identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"}
		server := baseServer(
			identity.User{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"},
			org,
			nil,
		)
		req := httptest.NewRequest(http.MethodPost, "/my/organization/roles", strings.NewReader("name=Escalations"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
		}
	})

	t.Run("edit role updates slug and palette", func(t *testing.T) {
		org := &identity.Org{
			ID:    "team-1",
			Slug:  "acme",
			Name:  "Acme Org",
			Roles: []identity.Role{{Slug: "qa-reviewer", Name: "QA Reviewer", Color: "var(--role-blue-bg)"}},
		}
		var updatedRoles []identity.Role
		server := &Server{
			authorizer: accesstest.Cerbos{},
			store:      taxonomy.NewMemoryStore(),
			identity: &identitytest.Store{
				GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
					return identitytest.Session(sessionSecret, "user-1", now.Add(time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return identity.User{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"}, nil
				},
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					current := *org
					return &current, nil
				},
				UpdateOrganizationFunc: func(ctx context.Context, sessionSecret, currentSlug, name, logoFileID string, roles []identity.Role) (identity.Org, error) {
					updatedRoles = append([]identity.Role(nil), roles...)
					current := *org
					current.Roles = append([]identity.Role(nil), roles...)
					return current, nil
				},
				ListOrganizationUsersFunc:       func(ctx context.Context, orgSlug string) ([]identity.User, error) { return nil, nil },
				ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) { return nil, nil },
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/roles", strings.NewReader("intent=set_role&role_slug=qa-reviewer&name=Lead+Reviewer"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
		}
		if len(updatedRoles) != 1 || updatedRoles[0].Slug != canonifyIdentityRoleSlug("Lead Reviewer") || updatedRoles[0].Name != "Lead Reviewer" {
			t.Fatalf("updated roles = %#v", updatedRoles)
		}
		if updatedRoles[0].Palette != identity.DefaultPalette("Lead Reviewer") {
			t.Fatalf("expected palette to be persisted, got %#v", updatedRoles[0])
		}
	})

	t.Run("delete role removes target role", func(t *testing.T) {
		org := &identity.Org{
			ID:   "team-1",
			Slug: "acme",
			Name: "Acme Org",
			Roles: []identity.Role{
				{Slug: "qa-reviewer", Name: "QA Reviewer"},
				{Slug: "approver", Name: "Approver"},
			},
		}
		var updatedRoles []identity.Role
		server := &Server{
			authorizer: accesstest.Cerbos{},
			store:      taxonomy.NewMemoryStore(),
			identity: &identitytest.Store{
				GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
					return identitytest.Session(sessionSecret, "user-1", now.Add(time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return identity.User{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"}, nil
				},
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					current := *org
					return &current, nil
				},
				UpdateOrganizationFunc: func(ctx context.Context, sessionSecret, currentSlug, name, logoFileID string, roles []identity.Role) (identity.Org, error) {
					updatedRoles = append([]identity.Role(nil), roles...)
					current := *org
					current.Roles = append([]identity.Role(nil), roles...)
					return current, nil
				},
				ListOrganizationUsersFunc:       func(ctx context.Context, orgSlug string) ([]identity.User, error) { return nil, nil },
				ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) { return nil, nil },
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/roles", strings.NewReader("intent=delete_role&role_slug=approver"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
		}
		if len(updatedRoles) != 1 || updatedRoles[0].Slug != "qa-reviewer" {
			t.Fatalf("updated roles = %#v", updatedRoles)
		}
	})

	t.Run("delete last catalog role is rejected", func(t *testing.T) {
		org := &identity.Org{
			ID:   "team-1",
			Slug: "acme",
			Name: "Acme Org",
			Roles: []identity.Role{
				{Slug: "operator", Name: "Operator"},
			},
		}
		updateCalled := false
		server := &Server{
			authorizer: accesstest.Cerbos{},
			store:      taxonomy.NewMemoryStore(),
			identity: &identitytest.Store{
				GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
					return identitytest.Session(sessionSecret, "user-1", now.Add(time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return identity.User{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"}, nil
				},
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					current := *org
					return &current, nil
				},
				UpdateOrganizationFunc: func(ctx context.Context, sessionSecret, currentSlug, name, logoFileID string, roles []identity.Role) (identity.Org, error) {
					updateCalled = true
					return identity.Org{}, errors.New("update should not be called")
				},
				ListOrganizationUsersFunc:       func(ctx context.Context, orgSlug string) ([]identity.User, error) { return nil, nil },
				ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) { return nil, nil },
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/roles", strings.NewReader("intent=delete_role&role_slug=operator"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), adminPolicyLastCatalogRole) {
			t.Fatalf("response = %d %q", rec.Code, rec.Body.String())
		}
		if updateCalled {
			t.Fatal("expected update organization not to be called")
		}
	})

	t.Run("role in use blocks edit and delete", func(t *testing.T) {
		org := &identity.Org{
			ID:   "team-1",
			Slug: "acme",
			Name: "Acme Org",
			Roles: []identity.Role{
				{Slug: "approver", Name: "Approver", Color: "var(--role-blue-bg)"},
			},
		}
		server := &Server{
			authorizer: accesstest.Cerbos{},
			store:      taxonomy.NewMemoryStore(),
			identity: &identitytest.Store{
				GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
					return identitytest.Session(sessionSecret, "user-1", now.Add(time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return identity.User{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"}, nil
				},
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					current := *org
					return &current, nil
				},
				ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
					return []identity.User{{ID: "member-1", Email: "member@example.com", Status: "active", RoleSlugs: []string{"approver"}}}, nil
				},
				ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
					return nil, nil
				},
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}

		reqEdit := httptest.NewRequest(http.MethodPost, "/my/organization/roles", strings.NewReader("intent=set_role&role_slug=approver&name=Lead+Approver"))
		reqEdit.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		reqEdit.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		recEdit := httptest.NewRecorder()
		testMux(server).ServeHTTP(recEdit, reqEdit)
		if recEdit.Code != http.StatusOK || !strings.Contains(recEdit.Body.String(), adminPolicyRoleInUse) {
			t.Fatalf("edit response = %d %q", recEdit.Code, recEdit.Body.String())
		}

		reqDelete := httptest.NewRequest(http.MethodPost, "/my/organization/roles", strings.NewReader("intent=delete_role&role_slug=approver"))
		reqDelete.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		reqDelete.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		recDelete := httptest.NewRecorder()
		testMux(server).ServeHTTP(recDelete, reqDelete)
		if recDelete.Code != http.StatusOK || !strings.Contains(recDelete.Body.String(), adminPolicyRoleInUse) {
			t.Fatalf("delete response = %d %q", recDelete.Code, recDelete.Body.String())
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		server := baseServer(
			identity.User{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"},
			&identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"},
			nil,
		)
		req := httptest.NewRequest(http.MethodPut, "/my/organization/roles", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})
}

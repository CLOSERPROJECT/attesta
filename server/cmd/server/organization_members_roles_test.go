package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleOrgAdminUsersSetRolesWithIdentity(t *testing.T) {
	now := time.Now().UTC()
	users := []identity.User{
		{
			ID:         "user-1",
			Email:      "owner@example.com",
			OrgSlug:    "acme",
			RoleSlugs:  []string{"qa-reviewer"},
			IsOrgAdmin: true,
			Status:     "active",
		},
		{
			ID:        "user-2",
			Email:     "member@example.com",
			OrgSlug:   "acme",
			RoleSlugs: []string{"qa-reviewer"},
			Status:    "active",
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
				return users[0], nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				org := identity.Org{
					ID:   "team-1",
					Slug: "acme",
					Name: "Acme Org",
					Roles: []identity.Role{
						{Slug: "qa-reviewer", Name: "QA Reviewer"},
						{Slug: "approver", Name: "Approver"},
					},
				}
				return &org, nil
			},
			ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
				return append([]identity.User(nil), users...), nil
			},
			SetUserRolesFunc: func(ctx context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
				userID := target.ID
				for idx := range users {
					if users[idx].ID != userID {
						continue
					}
					users[idx].RoleSlugs = append([]string(nil), roleSlugs...)
					users[idx].IsOrgAdmin = isOrgAdmin
					return users[idx], nil
				}
				return identity.User{}, identity.ErrNotFound
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	targetID := "user-2"
	req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=set_roles&userId="+targetID+"&roles=approver&is_org_admin=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if rec.Header().Get("Location") != "/my/organization/members" {
		t.Fatalf("location = %q, want /my/organization/members", rec.Header().Get("Location"))
	}
	if !users[1].IsOrgAdmin || !containsRole(users[1].RoleSlugs, "approver") {
		t.Fatalf("updated user = %#v", users[1])
	}

	selfID := "user-1"
	selfReq := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=set_roles&userId="+selfID+"&roles=approver"))
	selfReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	selfReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	selfRec := httptest.NewRecorder()

	testMux(server).ServeHTTP(selfRec, selfReq)

	if selfRec.Code != http.StatusSeeOther {
		t.Fatalf("self status = %d, want %d body=%q", selfRec.Code, http.StatusSeeOther, selfRec.Body.String())
	}
	if users[0].IsOrgAdmin {
		t.Fatalf("expected self demotion after peer admin exists, user=%#v", users[0])
	}
}

func TestHandleOrgAdminUsersSetRolesBlocksSoleSelfDemote(t *testing.T) {
	now := time.Now().UTC()
	users := []identity.User{
		{
			ID:         "user-1",
			Email:      "owner@example.com",
			OrgSlug:    "acme",
			RoleSlugs:  []string{"qa-reviewer"},
			IsOrgAdmin: true,
			Status:     "active",
		},
		{
			ID:        "user-2",
			Email:     "member@example.com",
			OrgSlug:   "acme",
			RoleSlugs: []string{"qa-reviewer"},
			Status:    "active",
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
				return users[0], nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				return &identity.Org{
					ID:    "team-1",
					Slug:  "acme",
					Name:  "Acme Org",
					Roles: []identity.Role{{Slug: "qa-reviewer", Name: "QA Reviewer"}},
				}, nil
			},
			ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
				return append([]identity.User(nil), users...), nil
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=set_roles&userId=user-1&roles=qa-reviewer"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), adminPolicySoleOrgAdminDemote) {
		t.Fatalf("expected sole Org admin message, got %q", rec.Body.String())
	}
	if !users[0].IsOrgAdmin {
		t.Fatal("sole admin roles must remain unchanged")
	}
}

func TestHandleOrgAdminUsersSetRolesAllowsSelfDemoteWhenPeersExist(t *testing.T) {
	now := time.Now().UTC()
	users := []identity.User{
		{
			ID:         "user-1",
			Email:      "owner@example.com",
			OrgSlug:    "acme",
			RoleSlugs:  []string{"qa-reviewer"},
			IsOrgAdmin: true,
			Status:     "active",
		},
		{
			ID:         "user-2",
			Email:      "co@example.com",
			OrgSlug:    "acme",
			IsOrgAdmin: true,
			Status:     "active",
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
				return users[0], nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				org := identity.Org{
					ID:   "team-1",
					Slug: "acme",
					Name: "Acme Org",
					Roles: []identity.Role{
						{Slug: "qa-reviewer", Name: "QA Reviewer"},
					},
				}
				return &org, nil
			},
			ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
				return append([]identity.User(nil), users...), nil
			},
			SetUserRolesFunc: func(ctx context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
				userID := target.ID
				for idx := range users {
					if users[idx].ID != userID {
						continue
					}
					users[idx].RoleSlugs = append([]string(nil), roleSlugs...)
					users[idx].IsOrgAdmin = isOrgAdmin
					return users[idx], nil
				}
				return identity.User{}, identity.ErrNotFound
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=set_roles&userId=user-1&roles=qa-reviewer"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusSeeOther, rec.Body.String())
	}
	if users[0].IsOrgAdmin {
		t.Fatalf("expected self demotion, user=%#v", users[0])
	}
	if !users[1].IsOrgAdmin {
		t.Fatalf("peer admin must remain, user=%#v", users[1])
	}
}

func TestHandleOrgAdminUsersSetRolesHidesPlatformAdmin(t *testing.T) {
	now := time.Now().UTC()
	t.Setenv("ADMIN_EMAIL", "platform@example.com")
	t.Setenv("ADMIN_PASSWORD", "secret-password")

	users := []identity.User{
		{
			ID:         "user-1",
			Email:      "owner@example.com",
			OrgSlug:    "acme",
			IsOrgAdmin: true,
			Status:     "active",
		},
		{
			ID:         "user-2",
			Email:      "platform@example.com",
			OrgSlug:    "acme",
			IsOrgAdmin: true,
			Status:     "active",
		},
	}
	updateCalls := 0
	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: &identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "user-1", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return users[0], nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				org := identity.Org{
					ID:   "team-1",
					Slug: "acme",
					Name: "Acme Org",
					Roles: []identity.Role{
						{Slug: "approver", Name: "Approver"},
					},
				}
				return &org, nil
			},
			ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
				return append([]identity.User(nil), users...), nil
			},
			SetUserRolesFunc: func(ctx context.Context, _ identity.User, _ []string, _ bool) (identity.User, error) {
				updateCalls++
				return identity.User{}, nil
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=set_roles&userId=user-2&roles=approver"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), oaErrorUserNotFound) {
		t.Fatalf("expected user not found, got %q", rec.Body.String())
	}
	if updateCalls != 0 {
		t.Fatalf("update calls = %d, want 0", updateCalls)
	}
}

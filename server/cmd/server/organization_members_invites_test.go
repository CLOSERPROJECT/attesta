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

func TestHandleOrgAdminUsersInviteWithIdentity(t *testing.T) {
	now := time.Now().UTC()
	inviteCalls := 0
	var invitedRoles []string
	var invitedAdmin bool
	var invitedRedirect string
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
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
				return nil, nil
			},
			InviteOrganizationUserFunc: func(ctx context.Context, sessionSecret, orgSlug, email, redirectURL string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
				inviteCalls++
				invitedRoles = append([]string(nil), roleSlugs...)
				invitedAdmin = isOrgAdmin
				invitedRedirect = redirectURL
				return identity.Membership{ID: "membership-1", Email: email}, nil
			},
			ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
				return []identity.User{{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"}}, nil
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=invite&email=new%40example.com&roles=approver&is_org_admin=1"))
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
	if inviteCalls != 1 || len(invitedRoles) != 1 || invitedRoles[0] != "approver" || !invitedAdmin {
		t.Fatalf("invite call = %d roles=%#v admin=%v", inviteCalls, invitedRoles, invitedAdmin)
	}
	if !strings.Contains(invitedRedirect, "/invite/accept") {
		t.Fatalf("redirect = %q", invitedRedirect)
	}
}

func TestHandleOrgAdminUsersInviteIdentityDuplicatePending(t *testing.T) {
	now := time.Now().UTC()
	inviteCalls := 0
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
				org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org", Roles: []identity.Role{{Slug: "approver", Name: "Approver"}}}
				return &org, nil
			},
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
				return []identity.Membership{{ID: "membership-1", Email: "pending@example.com", RoleSlugs: []string{"approver"}, Confirmed: false}}, nil
			},
			InviteOrganizationUserFunc: func(ctx context.Context, sessionSecret, orgSlug, email, redirectURL string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
				inviteCalls++
				return identity.Membership{}, nil
			},
			ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
				return nil, nil
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=invite&email=pending%40example.com&roles=approver"))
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
	if inviteCalls != 0 {
		t.Fatalf("invite calls = %d, want 0", inviteCalls)
	}
}

func TestHandleOrgAdminUsersInviteIdentityExistingAndCrossOrg(t *testing.T) {
	now := time.Now().UTC()
	updatedUsers := make(map[string][]string)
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
				org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org", Roles: []identity.Role{{Slug: "approver", Name: "Approver"}}}
				return &org, nil
			},
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
				return nil, nil
			},
			GetUserByEmailFunc: func(ctx context.Context, email string) (identity.User, error) {
				switch email {
				case "member@example.com":
					return identity.User{ID: "user-2", Email: email, OrgSlug: "acme", RoleSlugs: []string{"approver"}, Status: "active"}, nil
				case "other@example.com":
					return identity.User{ID: "user-3", Email: email, OrgSlug: "other-org", RoleSlugs: []string{"approver"}, Status: "active"}, nil
				default:
					return identity.User{}, identity.ErrNotFound
				}
			},
			SetUserRolesFunc: func(ctx context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
				userID := target.ID
				updatedUsers[userID] = append([]string(nil), roleSlugs...)
				return identity.User{ID: userID, RoleSlugs: roleSlugs, IsOrgAdmin: isOrgAdmin}, nil
			},
			ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
				return []identity.User{{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"}}, nil
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=invite&email=member%40example.com&roles=approver"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("existing member status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if rec.Header().Get("Location") != "/my/organization/members" {
		t.Fatalf("location = %q, want /my/organization/members", rec.Header().Get("Location"))
	}
	if len(updatedUsers["user-2"]) != 1 || updatedUsers["user-2"][0] != "approver" {
		t.Fatalf("updated user roles = %#v", updatedUsers)
	}

	reqOther := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=invite&email=other%40example.com&roles=approver"))
	reqOther.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqOther.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	recOther := httptest.NewRecorder()
	testMux(server).ServeHTTP(recOther, reqOther)
	if recOther.Code != http.StatusOK {
		t.Fatalf("cross-org status = %d, want %d", recOther.Code, http.StatusOK)
	}
	if !strings.Contains(recOther.Body.String(), oaErrorEmailCrossOrg) {
		t.Fatalf("expected cross-org error, got %q", recOther.Body.String())
	}
}

func TestHandleOrgAdminUsersDeleteInviteWithIdentity(t *testing.T) {
	now := time.Now().UTC()
	deletedMemberships := []string{}
	updatedUsers := map[string][]string{}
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
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
				return []identity.Membership{
					{ID: "membership-1", UserID: "user-1", Email: "owner@example.com", Confirmed: true},
					{ID: "membership-pending", UserID: "user-pending", Email: "pending@example.com", Confirmed: false},
					{ID: "membership-accepted", UserID: "user-2", Email: "member@example.com", Confirmed: true},
				}, nil
			},
			DeleteOrganizationMembershipFunc: func(ctx context.Context, sessionSecret, orgSlug, membershipID string) error {
				deletedMemberships = append(deletedMemberships, membershipID)
				return nil
			},
			GetUserByIDFunc: func(ctx context.Context, userID string) (identity.User, error) {
				return identity.User{ID: userID, Email: "pending@example.com", RoleSlugs: []string{"approver"}, Status: "pending"}, nil
			},
			SetUserRolesFunc: func(ctx context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
				userID := target.ID
				updatedUsers[userID] = append([]string(nil), roleSlugs...)
				return identity.User{ID: userID, RoleSlugs: roleSlugs, IsOrgAdmin: isOrgAdmin}, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"}
				return &org, nil
			},
			ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
				return []identity.User{{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"}}, nil
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=delete_invite&membership_id=membership-pending"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusSeeOther, rec.Body.String())
	}
	if rec.Header().Get("Location") != "/my/organization/members" {
		t.Fatalf("location = %q, want /my/organization/members", rec.Header().Get("Location"))
	}
	if len(deletedMemberships) != 1 || deletedMemberships[0] != "membership-pending" {
		t.Fatalf("deleted memberships = %#v", deletedMemberships)
	}
	if roles, ok := updatedUsers["user-pending"]; !ok || len(roles) != 0 {
		t.Fatalf("updated user roles = %#v", updatedUsers)
	}

	t.Run("rejects accepted membership", func(t *testing.T) {
		deletedMemberships = nil
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=delete_invite&membership_id=membership-accepted"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if !strings.Contains(rec.Body.String(), oaErrorInviteNotFound) {
			t.Fatalf("expected invite not found, got %q", rec.Body.String())
		}
		if len(deletedMemberships) != 0 {
			t.Fatalf("deleted memberships = %#v, want none", deletedMemberships)
		}
	})

	t.Run("requires membership id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=delete_invite"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if !strings.Contains(rec.Body.String(), oaErrorInviteRequired) {
			t.Fatalf("expected invite is required, got %q", rec.Body.String())
		}
	})
}

func TestIdentityOrgAdminHelpers(t *testing.T) {
	t.Setenv("PUBLIC_BASE_URL", "")
	if got := pagetest.SiteOf("").InviteURL(httptest.NewRequest(http.MethodGet, "/my/organization/users", nil)); !strings.Contains(got, "/invite/accept") {
		t.Fatalf("invite redirect = %q", got)
	}
	t.Setenv("PUBLIC_BASE_URL", "https://app.example")
	if got := pagetest.SiteOf("").InviteURL(httptest.NewRequest(http.MethodGet, "/my/organization/users", nil)); got != "https://app.example/invite/accept" {
		t.Fatalf("configured invite redirect = %q", got)
	}
	withAdmin := ensureOrgAdminRoleOption([]identity.Role{{Slug: "qa-reviewer", Name: "QA Reviewer"}})
	if len(withAdmin) != 2 || withAdmin[0].Slug != "org-admin" {
		t.Fatalf("with admin = %#v", withAdmin)
	}

	rows := buildOrgAdminInviteRowsFromMemberships([]identity.Membership{
		{Email: "pending@example.com", RoleSlugs: []string{"approver"}, Confirmed: false, InvitedAt: time.Now().Add(-8 * 24 * time.Hour)},
		{Email: "accepted@example.com", RoleSlugs: []string{"approver"}, Confirmed: true},
		{Email: "waiting@example.com", RoleSlugs: []string{"approver"}, Confirmed: false, InvitedAt: time.Now()},
	}, []identity.Role{{Slug: "approver", Name: "Approver"}}, time.Now())
	if len(rows) != 3 || rows[0].Status != "expired" || rows[1].Status != "accepted" || rows[2].Status != "pending" {
		t.Fatalf("invite rows = %#v", rows)
	}
	pendingOnly := pendingOrgAdminInviteRows(rows)
	if len(pendingOnly) != 1 || pendingOnly[0].Email != "waiting@example.com" {
		t.Fatalf("pending invite rows = %#v", pendingOnly)
	}
}

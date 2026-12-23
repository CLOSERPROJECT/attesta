package main

import (
	"bytes"
	"context"
	"errors"
	"log"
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

func TestHandleOrgAdminUsersDeleteUserWithIdentity(t *testing.T) {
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
					{ID: "membership-2", UserID: "user-2", Email: "member@example.com", Confirmed: true},
				}, nil
			},
			DeleteOrganizationMembershipFunc: func(ctx context.Context, sessionSecret, orgSlug, membershipID string) error {
				deletedMemberships = append(deletedMemberships, membershipID)
				return nil
			},
			GetUserByIDFunc: func(ctx context.Context, userID string) (identity.User, error) {
				return identity.User{ID: userID, Email: "member@example.com", RoleSlugs: []string{"approver"}, IsOrgAdmin: true, Status: "active"}, nil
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

	targetID := "user-2"
	req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=delete_user&userId="+targetID))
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
	if len(deletedMemberships) != 1 || deletedMemberships[0] != "membership-2" {
		t.Fatalf("deleted memberships = %#v", deletedMemberships)
	}
	if roles, ok := updatedUsers["user-2"]; !ok || len(roles) != 0 {
		t.Fatalf("updated user roles = %#v", updatedUsers)
	}
}

func TestHandleOrgAdminUsersDeleteUserHidesPlatformAdmin(t *testing.T) {
	now := time.Now().UTC()
	t.Setenv("ADMIN_EMAIL", "platform@example.com")
	t.Setenv("ADMIN_PASSWORD", "secret-password")

	deletedMemberships := []string{}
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
					{ID: "membership-1", TeamID: "team-1", UserID: "user-2", Email: "platform@example.com", Confirmed: true, IsOrgAdmin: true},
				}, nil
			},
			DeleteOrganizationMembershipFunc: func(ctx context.Context, sessionSecret, orgSlug, membershipID string) error {
				deletedMemberships = append(deletedMemberships, membershipID)
				return nil
			},
			ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
				return []identity.User{{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"}}, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"}
				return &org, nil
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=delete_user&userId=user-2"))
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
	if len(deletedMemberships) != 0 {
		t.Fatalf("deleted memberships = %#v, want none", deletedMemberships)
	}
}

func TestHandleOrgAdminUsersIdentityBranchErrors(t *testing.T) {
	now := time.Now().UTC()
	baseIdentity := func() *identitytest.Store {
		return &identitytest.Store{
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
			ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) { return nil, nil },
		}
	}

	t.Run("invite updates pending membership", func(t *testing.T) {
		fake := baseIdentity()
		updated := 0
		fake.ListOrganizationMembershipsFunc = func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
			return []identity.Membership{{ID: "membership-1", Email: "pending@example.com", Confirmed: false}}, nil
		}
		fake.UpdateOrganizationMembershipFunc = func(ctx context.Context, sessionSecret, orgSlug, membershipID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
			updated++
			return identity.Membership{ID: membershipID, Email: "pending@example.com"}, nil
		}
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=invite&email=pending%40example.com&roles=approver"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther || updated != 1 {
			t.Fatalf("pending update response = %d updated=%d location=%q", rec.Code, updated, rec.Header().Get("Location"))
		}
		if rec.Header().Get("Location") != "/my/organization/members" {
			t.Fatalf("location = %q, want /my/organization/members", rec.Header().Get("Location"))
		}
	})

	t.Run("set roles rejects unknown user", func(t *testing.T) {
		fake := baseIdentity()
		fake.ListOrganizationUsersFunc = func(ctx context.Context, orgSlug string) ([]identity.User, error) { return nil, nil }
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=set_roles&userId=missing&roles=approver"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorUserNotFound) {
			t.Fatalf("set roles unknown user response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("delete user rejects self", func(t *testing.T) {
		fake := baseIdentity()
		fake.ListOrganizationMembershipsFunc = func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
			return []identity.Membership{{ID: "membership-1", UserID: "user-1", Email: "owner@example.com", Confirmed: true}}, nil
		}
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=delete_user&userId=user-1"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), adminPolicySelfDelete) {
			t.Fatalf("delete self response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("invite rejects unknown role", func(t *testing.T) {
		fake := baseIdentity()
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=invite&email=user%40example.com&roles=missing"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorRoleNotFound) {
			t.Fatalf("invite unknown role response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("invite handles existing user lookup failure", func(t *testing.T) {
		fake := baseIdentity()
		fake.ListOrganizationMembershipsFunc = func(ctx context.Context, orgSlug string) ([]identity.Membership, error) { return nil, nil }
		fake.GetUserByEmailFunc = func(ctx context.Context, email string) (identity.User, error) {
			return identity.User{}, errors.New("boom")
		}
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=invite&email=user%40example.com&roles=approver"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorInviteLoadUserFailed) {
			t.Fatalf("invite lookup failure response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("set roles handles update failure", func(t *testing.T) {
		fake := baseIdentity()
		fake.ListOrganizationUsersFunc = func(ctx context.Context, orgSlug string) ([]identity.User, error) {
			return []identity.User{{ID: "user-2", Email: "member@example.com", OrgSlug: "acme", RoleSlugs: []string{"approver"}, Status: "active"}}, nil
		}
		fake.SetUserRolesFunc = func(ctx context.Context, _ identity.User, _ []string, _ bool) (identity.User, error) {
			return identity.User{}, errors.New("boom")
		}
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=set_roles&userId=user-2&roles=approver&is_org_admin=1"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorUsersUpdateRolesFailed) {
			t.Fatalf("set roles update failure response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("delete user handles delete failure", func(t *testing.T) {
		fake := baseIdentity()
		fake.ListOrganizationMembershipsFunc = func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
			return []identity.Membership{{ID: "membership-2", UserID: "user-2", Email: "member@example.com", Confirmed: true}}, nil
		}
		fake.DeleteOrganizationMembershipFunc = func(ctx context.Context, sessionSecret, orgSlug, membershipID string) error {
			return errors.New("boom")
		}
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=delete_user&userId=user-2"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorUsersDeleteFailed) {
			t.Fatalf("delete failure response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("update org handles duplicate slug", func(t *testing.T) {
		fake := baseIdentity()
		fake.GetOrganizationBySlugFunc = func(ctx context.Context, slug string) (*identity.Org, error) {
			switch slug {
			case "acme":
				org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"}
				return &org, nil
			case "other-org":
				org := identity.Org{ID: "team-2", Slug: "other-org", Name: "Other Org"}
				return &org, nil
			default:
				return nil, identity.ErrNotFound
			}
		}
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=update_org&name=Other+Org"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorOrgSlugExists) {
			t.Fatalf("update org duplicate response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("update org handles update failure", func(t *testing.T) {
		fake := baseIdentity()
		fake.GetOrganizationBySlugFunc = func(ctx context.Context, slug string) (*identity.Org, error) {
			org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"}
			return &org, nil
		}
		fake.UpdateOrganizationFunc = func(ctx context.Context, sessionSecret, currentSlug, name, logoFileID string, roles []identity.Role) (identity.Org, error) {
			return identity.Org{}, errors.New("boom")
		}
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=update_org&name=Updated+Org"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorOrgUpdateFailed) {
			t.Fatalf("update org failure response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("delete user handles label cleanup failure", func(t *testing.T) {
		fake := baseIdentity()
		fake.ListOrganizationMembershipsFunc = func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
			return []identity.Membership{{ID: "membership-2", UserID: "user-2", Email: "member@example.com", Confirmed: true}}, nil
		}
		fake.DeleteOrganizationMembershipFunc = func(ctx context.Context, sessionSecret, orgSlug, membershipID string) error { return nil }
		fake.GetUserByIDFunc = func(ctx context.Context, userID string) (identity.User, error) {
			return identity.User{ID: userID, RoleSlugs: []string{"approver"}, IsOrgAdmin: true}, nil
		}
		fake.SetUserRolesFunc = func(ctx context.Context, _ identity.User, _ []string, _ bool) (identity.User, error) {
			return identity.User{}, errors.New("boom")
		}
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=delete_user&userId=user-2"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorUsersDeleteFailed) {
			t.Fatalf("delete cleanup failure response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("invite handles membership list failure", func(t *testing.T) {
		fake := baseIdentity()
		fake.ListOrganizationMembershipsFunc = func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
			return nil, errors.New("boom")
		}
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=invite&email=user%40example.com&roles=approver"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorInviteLoadUsersFailed) {
			t.Fatalf("invite membership failure response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("invite handles update membership failure", func(t *testing.T) {
		fake := baseIdentity()
		fake.ListOrganizationMembershipsFunc = func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
			return []identity.Membership{{ID: "membership-1", Email: "pending@example.com", Confirmed: false}}, nil
		}
		fake.UpdateOrganizationMembershipFunc = func(ctx context.Context, sessionSecret, orgSlug, membershipID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
			return identity.Membership{}, errors.New("boom")
		}
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=invite&email=pending%40example.com&roles=approver"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorInviteFailed) {
			t.Fatalf("invite update membership failure response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("invite handles confirmed user label update failure", func(t *testing.T) {
		fake := baseIdentity()
		fake.ListOrganizationMembershipsFunc = func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
			return []identity.Membership{{ID: "membership-1", UserID: "user-2", Email: "member@example.com", Confirmed: true}}, nil
		}
		fake.SetUserRolesFunc = func(ctx context.Context, _ identity.User, _ []string, _ bool) (identity.User, error) {
			return identity.User{}, errors.New("boom")
		}
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=invite&email=member%40example.com&roles=approver"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorInviteUpdateRolesFailed) {
			t.Fatalf("invite confirmed label failure response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("invite handles create invite failure", func(t *testing.T) {
		fake := baseIdentity()
		fake.ListOrganizationMembershipsFunc = func(ctx context.Context, orgSlug string) ([]identity.Membership, error) { return nil, nil }
		fake.GetUserByEmailFunc = func(ctx context.Context, email string) (identity.User, error) {
			return identity.User{}, identity.ErrNotFound
		}
		fake.InviteOrganizationUserFunc = func(ctx context.Context, sessionSecret, orgSlug, email, redirectURL string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
			return identity.Membership{}, errors.New("boom")
		}
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=invite&email=new%40example.com&roles=approver"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorInviteFailed) {
			t.Fatalf("invite create failure response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("invite logs precise create invite failure", func(t *testing.T) {
		fake := baseIdentity()
		fake.ListOrganizationMembershipsFunc = func(ctx context.Context, orgSlug string) ([]identity.Membership, error) { return nil, nil }
		fake.GetUserByEmailFunc = func(ctx context.Context, email string) (identity.User, error) {
			return identity.User{}, identity.ErrNotFound
		}
		fake.InviteOrganizationUserFunc = func(ctx context.Context, sessionSecret, orgSlug, email, redirectURL string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
			return identity.Membership{}, errors.New("appwrite memberships.create: duplicate membership state")
		}
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}

		var logs bytes.Buffer
		oldWriter := log.Writer()
		oldFlags := log.Flags()
		oldPrefix := log.Prefix()
		log.SetOutput(&logs)
		log.SetFlags(0)
		log.SetPrefix("")
		t.Cleanup(func() {
			log.SetOutput(oldWriter)
			log.SetFlags(oldFlags)
			log.SetPrefix(oldPrefix)
		})

		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=invite&email=new%40example.com&roles=approver"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorInviteFailed) {
			t.Fatalf("invite create failure response = %d %q", rec.Code, rec.Body.String())
		}
		logOutput := logs.String()
		if !strings.Contains(logOutput, "failed to create invite for new@example.com in organization acme") {
			t.Fatalf("expected contextual log message, got %q", logOutput)
		}
		if !strings.Contains(logOutput, "appwrite memberships.create: duplicate membership state") {
			t.Fatalf("expected precise invite error in logs, got %q", logOutput)
		}
	})

	t.Run("set roles rejects unknown role", func(t *testing.T) {
		fake := baseIdentity()
		fake.ListOrganizationUsersFunc = func(ctx context.Context, orgSlug string) ([]identity.User, error) {
			return []identity.User{{ID: "user-2", Email: "member@example.com", OrgSlug: "acme", RoleSlugs: []string{"approver"}, Status: "active"}}, nil
		}
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=set_roles&userId=user-2&roles=missing"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorRoleNotFound) {
			t.Fatalf("set roles unknown role response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("delete user handles load user failure", func(t *testing.T) {
		fake := baseIdentity()
		fake.ListOrganizationMembershipsFunc = func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
			return []identity.Membership{{ID: "membership-2", UserID: "user-2", Email: "member@example.com", Confirmed: true}}, nil
		}
		fake.DeleteOrganizationMembershipFunc = func(ctx context.Context, sessionSecret, orgSlug, membershipID string) error { return nil }
		fake.GetUserByIDFunc = func(ctx context.Context, userID string) (identity.User, error) {
			return identity.User{}, errors.New("boom")
		}
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=delete_user&userId=user-2"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorUsersDeleteFailed) {
			t.Fatalf("delete load user failure response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("update org handles org not found", func(t *testing.T) {
		fake := baseIdentity()
		fake.GetOrganizationBySlugFunc = func(ctx context.Context, slug string) (*identity.Org, error) {
			return nil, identity.ErrNotFound
		}
		server := &Server{
			authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: fake, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=update_org&name=Updated+Org"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("update org not found response = %d", rec.Code)
		}
	})
}

func TestHandleOrgAdminUsersIdentityAdditionalBranches(t *testing.T) {
	now := time.Now().UTC()
	baseServer := func(user identity.User) *Server {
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
					org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org", Roles: []identity.Role{{Slug: "approver", Name: "Approver"}}}
					return &org, nil
				},
				ListOrganizationUsersFunc:       func(ctx context.Context, orgSlug string) ([]identity.User, error) { return nil, nil },
				ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) { return nil, nil },
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
	}

	t.Run("get and unsupported action", func(t *testing.T) {
		server := baseServer(identity.User{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"})
		getReq := httptest.NewRequest(http.MethodGet, "/my/organization/users", nil)
		getReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		getRec := httptest.NewRecorder()
		testMux(server).ServeHTTP(getRec, getReq)
		if getRec.Code != http.StatusSeeOther {
			t.Fatalf("get status = %d, want %d", getRec.Code, http.StatusSeeOther)
		}
		if getRec.Header().Get("Location") != "/my/organization/profile" {
			t.Fatalf("get location = %q, want /my/organization/profile", getRec.Header().Get("Location"))
		}

		postReq := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=unsupported"))
		postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		postReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		postRec := httptest.NewRecorder()
		testMux(server).ServeHTTP(postRec, postReq)
		if postRec.Code != http.StatusOK || !strings.Contains(postRec.Body.String(), oaErrorUsersUnsupported) {
			t.Fatalf("post response = %d %q", postRec.Code, postRec.Body.String())
		}
	})

	t.Run("default invite validation and missing user ids", func(t *testing.T) {
		server := baseServer(identity.User{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"})
		tests := []struct {
			body string
			want string
		}{
			{body: "", want: oaErrorEmailRequired},
			{body: "intent=set_roles", want: oaErrorUserRequired},
			{body: "intent=delete_user", want: oaErrorUserRequired},
			{body: "intent=delete_invite", want: oaErrorInviteRequired},
		}
		for _, tc := range tests {
			req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
			rec := httptest.NewRecorder()
			testMux(server).ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("body=%q response=%d %q", tc.body, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("actions without org context redirect to onboarding", func(t *testing.T) {
		server := baseServer(identity.User{ID: "user-1", Email: "owner@example.com", IsOrgAdmin: true, Status: "active"})

		reqInvite := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=invite&email=user%40example.com"))
		reqInvite.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		reqInvite.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		recInvite := httptest.NewRecorder()
		testMux(server).ServeHTTP(recInvite, reqInvite)
		if recInvite.Code != http.StatusSeeOther || recInvite.Header().Get("Location") != page.OnboardingPath {
			t.Fatalf("invite response = %d %q", recInvite.Code, recInvite.Header().Get("Location"))
		}
	})

	t.Run("create org intent unsupported when org already exists", func(t *testing.T) {
		server := baseServer(identity.User{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"})
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=create_org&name=Fresh+Org"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorUsersUnsupported) {
			t.Fatalf("response = %d %q", rec.Code, rec.Body.String())
		}
	})
}

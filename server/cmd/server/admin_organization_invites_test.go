package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleAdminOrgsInviteOrgAdminWithPlatformAdmin(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	var loginEmail string
	var inviteOrgSlug string
	var inviteEmail string
	var inviteRedirect string
	var inviteSessionSecret string
	var deletedSecret string

	server := &adminTestArea{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				loginEmail = email
				return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "platform-user", Email: "admin@example.com", Status: "active"}, nil
			},
			ListOrganizationsFunc: func(ctx context.Context) ([]identity.Org, error) {
				return []identity.Org{{ID: "team-1", Slug: "acme", Name: "Acme Org"}}, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				if strings.TrimSpace(slug) != "acme" {
					return nil, identity.ErrNotFound
				}
				org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"}
				return &org, nil
			},
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
				return []identity.Membership{{ID: "membership-admin", UserID: "platform-user", Email: "admin@example.com", Confirmed: true, IsOrgAdmin: true}}, nil
			},
			GetUserByEmailFunc: func(ctx context.Context, email string) (identity.User, error) {
				return identity.User{ID: "user-2", Email: email, Status: "active"}, nil
			},
			InviteOrganizationUserFunc: func(ctx context.Context, sessionSecret, orgSlug, email, redirectURL string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
				inviteSessionSecret = sessionSecret
				inviteOrgSlug = orgSlug
				inviteEmail = email
				inviteRedirect = redirectURL
				if !isOrgAdmin {
					t.Fatal("expected org-admin invite to request owner access")
				}
				if len(roleSlugs) != 0 {
					t.Fatalf("roleSlugs = %#v, want none", roleSlugs)
				}
				return identity.Membership{ID: "membership-1", Email: email, IsOrgAdmin: true}, nil
			},
			DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error {
				deletedSecret = sessionSecret
				return nil
			},
		},
		site: pagetest.SiteOf(consoleTemplates()),
		now:  func() time.Time { return now },
	}

	form := url.Values{}
	form.Set("intent", "invite_org_admin")
	form.Set("org_slug", "acme")
	form.Set("email", "owner@example.com")
	req := httptest.NewRequest(http.MethodPost, "http://attesta.local/admin/organizations", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if inviteOrgSlug != "acme" || inviteEmail != "owner@example.com" {
		t.Fatalf("invite args = %q %q", inviteOrgSlug, inviteEmail)
	}
	if inviteSessionSecret != "platform-session" || loginEmail != "admin@example.com" || deletedSecret != "platform-session" {
		t.Fatalf("session wiring invite=%q login=%q deleted=%q", inviteSessionSecret, loginEmail, deletedSecret)
	}
	if inviteRedirect != "http://attesta.local/invite/accept" {
		t.Fatalf("invite redirect = %q", inviteRedirect)
	}
	if !strings.Contains(rec.Body.String(), "PLATFORM_ADMIN organizations 1 pa_confirmation_invite_sent") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestHandleAdminOrgsInviteOrgAdminSendsInviteForUnknownEmail(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	var loginEmail string
	var inviteSessionSecret string
	var inviteEmail string
	var inviteRedirect string
	var deletedSecret string

	server := &adminTestArea{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				loginEmail = email
				return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "platform-user", Email: "admin@example.com", Status: "active"}, nil
			},
			ListOrganizationsFunc: func(ctx context.Context) ([]identity.Org, error) {
				return []identity.Org{{ID: "team-1", Slug: "acme", Name: "Acme Org"}}, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				if strings.TrimSpace(slug) != "acme" {
					return nil, identity.ErrNotFound
				}
				org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"}
				return &org, nil
			},
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
				return []identity.Membership{{ID: "membership-admin", UserID: "platform-user", Email: "admin@example.com", Confirmed: true, IsOrgAdmin: true}}, nil
			},
			GetUserByEmailFunc: func(ctx context.Context, email string) (identity.User, error) {
				return identity.User{}, identity.ErrNotFound
			},
			InviteOrganizationUserFunc: func(ctx context.Context, sessionSecret, orgSlug, email, redirectURL string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
				inviteSessionSecret = sessionSecret
				inviteEmail = email
				inviteRedirect = redirectURL
				return identity.Membership{ID: "membership-2", Email: email, IsOrgAdmin: true}, nil
			},
			DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error {
				deletedSecret = sessionSecret
				return nil
			},
		},
		site: pagetest.SiteOf(consoleTemplates()),
		now:  func() time.Time { return now },
	}

	form := url.Values{}
	form.Set("intent", "invite_org_admin")
	form.Set("org_slug", "acme")
	form.Set("email", "new-owner@example.com")
	req := httptest.NewRequest(http.MethodPost, "http://attesta.local/admin/organizations", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if loginEmail != "admin@example.com" || inviteSessionSecret != "platform-session" || inviteEmail != "new-owner@example.com" {
		t.Fatalf("invite wiring login=%q session=%q email=%q", loginEmail, inviteSessionSecret, inviteEmail)
	}
	if inviteRedirect != "http://attesta.local/invite/accept" || deletedSecret != "platform-session" {
		t.Fatalf("redirect=%q deleted=%q", inviteRedirect, deletedSecret)
	}
	if !strings.Contains(rec.Body.String(), "PLATFORM_ADMIN organizations 1 pa_confirmation_invite_sent") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestHandleAdminOrgsInviteOrgAdminUpdatesExistingMembershipOnly(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	var loginEmail string
	var updateMembershipID string
	var deletedSecret string

	server := &adminTestArea{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				loginEmail = email
				return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "platform-user", Email: "admin@example.com", Status: "active"}, nil
			},
			ListOrganizationsFunc: func(ctx context.Context) ([]identity.Org, error) {
				return []identity.Org{{ID: "team-1", Slug: "acme", Name: "Acme Org"}}, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"}
				return &org, nil
			},
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
				return []identity.Membership{
					{ID: "membership-admin", UserID: "platform-user", Email: "admin@example.com", Confirmed: true, IsOrgAdmin: true},
					{ID: "membership-1", Email: "member@example.com", Confirmed: true, IsOrgAdmin: false},
				}, nil
			},
			UpdateOrganizationMembershipAsAdminFunc: func(ctx context.Context, orgSlug, membershipID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
				updateMembershipID = membershipID
				return identity.Membership{ID: membershipID, Email: "member@example.com", Confirmed: true, IsOrgAdmin: true}, nil
			},
			DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error {
				deletedSecret = sessionSecret
				return nil
			},
		},
		site: pagetest.SiteOf(consoleTemplates()),
		now:  func() time.Time { return now },
	}

	form := url.Values{}
	form.Set("intent", "invite_org_admin")
	form.Set("org_slug", "acme")
	form.Set("email", "member@example.com")
	req := httptest.NewRequest(http.MethodPost, "http://attesta.local/admin/organizations", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if updateMembershipID != "membership-1" {
		t.Fatalf("update membership id = %q", updateMembershipID)
	}
	if loginEmail != "admin@example.com" || deletedSecret != "platform-session" {
		t.Fatalf("login=%q deleted=%q", loginEmail, deletedSecret)
	}
	if !strings.Contains(rec.Body.String(), "PLATFORM_ADMIN organizations 1 pa_confirmation_org_admin_access_updated") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestHandleAdminOrgsInviteOrgAdminErrors(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()

	t.Run("already org admin", func(t *testing.T) {
		server := &adminTestArea{
			authorizer: accesstest.Cerbos{},
			identity: &identitytest.Store{
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return identity.User{ID: "platform-user", Email: "admin@example.com", Status: "active"}, nil
				},
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"}
					return &org, nil
				},
				ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
					return []identity.Membership{
						{ID: "membership-admin", UserID: "platform-user", Email: "admin@example.com", Confirmed: true, IsOrgAdmin: true},
						{ID: "membership-1", Email: "member@example.com", Confirmed: true, IsOrgAdmin: true},
					}, nil
				},
				DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error { return nil },
			},
			site: pagetest.SiteOf(consoleTemplates()),
			now:  func() time.Time { return now },
		}
		form := url.Values{}
		form.Set("intent", "invite_org_admin")
		form.Set("org_slug", "acme")
		form.Set("email", "member@example.com")
		req := httptest.NewRequest(http.MethodPost, "http://attesta.local/admin/organizations", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		server.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "pa_confirmation_org_admin_access_assigned") {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("reject cross-org email", func(t *testing.T) {
		server := &adminTestArea{
			authorizer: accesstest.Cerbos{},
			identity: &identitytest.Store{
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return identity.User{ID: "platform-user", Email: "admin@example.com", Status: "active"}, nil
				},
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"}
					return &org, nil
				},
				ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
					return []identity.Membership{{ID: "membership-admin", UserID: "platform-user", Email: "admin@example.com", Confirmed: true, IsOrgAdmin: true}}, nil
				},
				GetUserByEmailFunc: func(ctx context.Context, email string) (identity.User, error) {
					return identity.User{ID: "user-2", Email: email, OrgSlug: "other-org", Status: "active"}, nil
				},
				DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error { return nil },
			},
			site: pagetest.SiteOf(consoleTemplates()),
			now:  func() time.Time { return now },
		}
		form := url.Values{}
		form.Set("intent", "invite_org_admin")
		form.Set("org_slug", "acme")
		form.Set("email", "owner@example.com")
		req := httptest.NewRequest(http.MethodPost, "http://attesta.local/admin/organizations", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		server.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), emailInOtherOrgKey) {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing email", func(t *testing.T) {
		server := &adminTestArea{
			authorizer: accesstest.Cerbos{}, identity: &identitytest.Store{}, site: pagetest.SiteOf(consoleTemplates()), now: func() time.Time { return now }}
		form := url.Values{}
		form.Set("intent", "invite_org_admin")
		form.Set("org_slug", "acme")
		req := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		server.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "pa_error_email_required") {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing organization", func(t *testing.T) {
		server := &adminTestArea{
			authorizer: accesstest.Cerbos{}, identity: &identitytest.Store{}, site: pagetest.SiteOf(consoleTemplates()), now: func() time.Time { return now }}
		form := url.Values{}
		form.Set("intent", "invite_org_admin")
		form.Set("email", "owner@example.com")
		req := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		server.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "pa_error_organization_required") {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("organization not found", func(t *testing.T) {
		server := &adminTestArea{
			authorizer: accesstest.Cerbos{},
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					return nil, identity.ErrNotFound
				},
			},
			site: pagetest.SiteOf(consoleTemplates()),
			now:  func() time.Time { return now },
		}
		form := url.Values{}
		form.Set("intent", "invite_org_admin")
		form.Set("org_slug", "acme")
		form.Set("email", "owner@example.com")
		req := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		server.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), organizationNotFoundKey) {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("platform appwrite login fails", func(t *testing.T) {
		server := &adminTestArea{
			authorizer: accesstest.Cerbos{},
			identity: &identitytest.Store{
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identity.Session{}, identity.ErrUnauthorized
				},
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"}
					return &org, nil
				},
			},
			site: pagetest.SiteOf(consoleTemplates()),
			now:  func() time.Time { return now },
		}
		form := url.Values{}
		form.Set("intent", "invite_org_admin")
		form.Set("org_slug", "acme")
		form.Set("email", "owner@example.com")
		req := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		server.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), inviteFailedKey) {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("existing user lookup failure", func(t *testing.T) {
		server := &adminTestArea{
			authorizer: accesstest.Cerbos{},
			identity: &identitytest.Store{
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return identity.User{ID: "platform-user", Email: "admin@example.com", Status: "active"}, nil
				},
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"}
					return &org, nil
				},
				ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
					return []identity.Membership{{ID: "membership-admin", UserID: "platform-user", Email: "admin@example.com", Confirmed: true, IsOrgAdmin: true}}, nil
				},
				GetUserByEmailFunc: func(ctx context.Context, email string) (identity.User, error) {
					return identity.User{}, errors.New("boom")
				},
				DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error { return nil },
			},
			site: pagetest.SiteOf(consoleTemplates()),
			now:  func() time.Time { return now },
		}
		form := url.Values{}
		form.Set("intent", "invite_org_admin")
		form.Set("org_slug", "acme")
		form.Set("email", "owner@example.com")
		req := httptest.NewRequest(http.MethodPost, "http://attesta.local/admin/organizations", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		server.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), inviteFailedKey) {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("invite failure", func(t *testing.T) {
		server := &adminTestArea{
			authorizer: accesstest.Cerbos{},
			identity: &identitytest.Store{
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return identity.User{ID: "platform-user", Email: "admin@example.com", Status: "active"}, nil
				},
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"}
					return &org, nil
				},
				ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
					return []identity.Membership{{ID: "membership-admin", UserID: "platform-user", Email: "admin@example.com", Confirmed: true, IsOrgAdmin: true}}, nil
				},
				GetUserByEmailFunc: func(ctx context.Context, email string) (identity.User, error) {
					return identity.User{}, identity.ErrNotFound
				},
				InviteOrganizationUserFunc: func(ctx context.Context, sessionSecret, orgSlug, email, redirectURL string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
					return identity.Membership{}, errors.New("boom")
				},
				DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error { return nil },
			},
			site: pagetest.SiteOf(consoleTemplates()),
			now:  func() time.Time { return now },
		}
		form := url.Values{}
		form.Set("intent", "invite_org_admin")
		form.Set("org_slug", "acme")
		form.Set("email", "owner@example.com")
		req := httptest.NewRequest(http.MethodPost, "http://attesta.local/admin/organizations", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		server.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), inviteFailedKey) {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})
}

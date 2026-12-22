package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleInviteAcceptAffiliationGate(t *testing.T) {
	now := time.Date(2026, 2, 27, 10, 0, 0, 0, time.UTC)

	t.Run("cross-org affiliated rejects without AcceptInvite", func(t *testing.T) {
		acceptCalled := false
		server := &Server{
			identity: &identitytest.Store{
				GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
					return identity.User{ID: userID, Email: "member@example.com", OrgSlug: "acme"}, nil
				},
				GetOrganizationBySlugFunc: func(_ context.Context, slug string) (*identity.Org, error) {
					if slug != "acme" {
						return nil, identity.ErrNotFound
					}
					return &identity.Org{ID: "team-acme", Slug: "acme", Name: "Acme"}, nil
				},
				AcceptInviteFunc: func(_ context.Context, _, _, _, _ string) (identity.Session, error) {
					acceptCalled = true
					return identity.Session{}, errors.New("should not be called")
				},
			},
			store: taxonomy.NewMemoryStore(),
			now:   time.Now,
		}
		req := httptest.NewRequest(http.MethodGet, "/invite/accept?teamId=team-other&membershipId=membership-1&userId=user-1&secret=secret-1", nil)
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
		if !strings.Contains(rec.Body.String(), "already belongs to another organization") {
			t.Fatalf("body = %q", rec.Body.String())
		}
		if acceptCalled {
			t.Fatal("AcceptInvite must not be called for cross-org invite")
		}
	})

	t.Run("same-org affiliated allows AcceptInvite", func(t *testing.T) {
		acceptCalled := false
		server := &Server{
			identity: &identitytest.Store{
				GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
					return identity.User{ID: userID, Email: "member@example.com", OrgSlug: "acme"}, nil
				},
				GetOrganizationBySlugFunc: func(_ context.Context, slug string) (*identity.Org, error) {
					if slug != "acme" {
						return nil, identity.ErrNotFound
					}
					return &identity.Org{ID: "team-acme", Slug: "acme", Name: "Acme"}, nil
				},
				AcceptInviteFunc: func(_ context.Context, teamID, membershipID, userID, secret string) (identity.Session, error) {
					acceptCalled = true
					return identitytest.Session("invite-session", userID, now.Add(24*time.Hour)), nil
				},
				GetCurrentUserFunc: func(_ context.Context, _ string) (identity.User, error) {
					return identity.User{ID: "user-1", Email: "member@example.com", OrgSlug: "acme", PasswordSet: true}, nil
				},
			},
			store: taxonomy.NewMemoryStore(),
			now:   time.Now,
		}
		req := httptest.NewRequest(http.MethodGet, "/invite/accept?teamId=team-acme&membershipId=membership-1&userId=user-1&secret=secret-1", nil)
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusSeeOther, rec.Body.String())
		}
		if !acceptCalled {
			t.Fatal("AcceptInvite must be called for same-org re-invite")
		}
	})

	t.Run("unaffiliated allows AcceptInvite", func(t *testing.T) {
		acceptCalled := false
		server := &Server{
			identity: &identitytest.Store{
				GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
					return identity.User{ID: userID, Email: "new@example.com"}, nil
				},
				AcceptInviteFunc: func(_ context.Context, teamID, membershipID, userID, secret string) (identity.Session, error) {
					acceptCalled = true
					return identitytest.Session("invite-session", userID, now.Add(24*time.Hour)), nil
				},
				GetCurrentUserFunc: func(_ context.Context, _ string) (identity.User, error) {
					return identity.User{ID: "user-1", Email: "new@example.com", PasswordSet: true}, nil
				},
			},
			store: taxonomy.NewMemoryStore(),
			now:   time.Now,
		}
		req := httptest.NewRequest(http.MethodGet, "/invite/accept?teamId=team-acme&membershipId=membership-1&userId=user-1&secret=secret-1", nil)
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
		}
		if !acceptCalled {
			t.Fatal("AcceptInvite must be called for unaffiliated invitee")
		}
	})

	t.Run("get organization by slug failure returns 500", func(t *testing.T) {
		acceptCalled := false
		server := &Server{
			identity: &identitytest.Store{
				GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
					return identity.User{ID: userID, Email: "member@example.com", OrgSlug: "acme"}, nil
				},
				GetOrganizationBySlugFunc: func(_ context.Context, _ string) (*identity.Org, error) {
					return nil, errors.New("get org by slug down")
				},
				AcceptInviteFunc: func(_ context.Context, _, _, _, _ string) (identity.Session, error) {
					acceptCalled = true
					return identity.Session{}, errors.New("should not be called")
				},
			},
			store: taxonomy.NewMemoryStore(),
			now:   time.Now,
		}
		req := httptest.NewRequest(http.MethodGet, "/invite/accept?teamId=team-other&membershipId=membership-1&userId=user-1&secret=secret-1", nil)
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
		if acceptCalled {
			t.Fatal("AcceptInvite must not be called when get org by slug fails")
		}
	})
}

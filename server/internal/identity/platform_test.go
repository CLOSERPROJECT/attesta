package identity_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
)

func TestSignInPlatformAdmin(t *testing.T) {
	t.Run("missing identity", func(t *testing.T) {
		t.Setenv("ADMIN_EMAIL", "admin@example.com")
		t.Setenv("ADMIN_PASSWORD", "change-me")
		var store identity.Store
		if _, err := identity.SignInPlatformAdmin(context.Background(), store); !errors.Is(err, identity.ErrUnauthorized) {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("login failure", func(t *testing.T) {
		t.Setenv("ADMIN_EMAIL", "admin@example.com")
		t.Setenv("ADMIN_PASSWORD", "change-me")
		store := &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				return identity.Session{}, identity.ErrUnauthorized
			},
		}
		if _, err := identity.SignInPlatformAdmin(context.Background(), store); !errors.Is(err, identity.ErrUnauthorized) {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestEnsurePlatformAdmin(t *testing.T) {
	t.Run("no identity or creds is a no-op", func(t *testing.T) {
		var store identity.Store
		if err := identity.EnsurePlatformAdmin(context.Background(), store); err != nil {
			t.Fatalf("error = %v", err)
		}

		t.Setenv("ADMIN_EMAIL", "")
		t.Setenv("ADMIN_PASSWORD", "")
		store = &identitytest.Store{
			EnsurePlatformAdminAccountFunc: func(ctx context.Context, email, password string) error {
				t.Fatal("did not expect bootstrap call")
				return nil
			},
		}
		if err := identity.EnsurePlatformAdmin(context.Background(), store); err != nil {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("delegates to identity store", func(t *testing.T) {
		t.Setenv("ADMIN_EMAIL", "ADMIN@example.com")
		t.Setenv("ADMIN_PASSWORD", "change-me")
		var gotEmail string
		var gotPassword string
		store := &identitytest.Store{
			EnsurePlatformAdminAccountFunc: func(ctx context.Context, email, password string) error {
				gotEmail = email
				gotPassword = password
				return nil
			},
		}
		if err := identity.EnsurePlatformAdmin(context.Background(), store); err != nil {
			t.Fatalf("error = %v", err)
		}
		if gotEmail != "admin@example.com" || gotPassword != "change-me" {
			t.Fatalf("bootstrap args = %q %q", gotEmail, gotPassword)
		}
	})

	t.Run("returns identity bootstrap error", func(t *testing.T) {
		t.Setenv("ADMIN_EMAIL", "admin@example.com")
		t.Setenv("ADMIN_PASSWORD", "change-me")
		store := &identitytest.Store{
			EnsurePlatformAdminAccountFunc: func(ctx context.Context, email, password string) error {
				return errors.New("boom")
			},
		}
		if err := identity.EnsurePlatformAdmin(context.Background(), store); err == nil || err.Error() != "boom" {
			t.Fatalf("error = %v, want boom", err)
		}
	})

	t.Run("retries identity-not-found while Appwrite boots", func(t *testing.T) {
		t.Setenv("ADMIN_EMAIL", "admin@example.com")
		t.Setenv("ADMIN_PASSWORD", "change-me")
		prevTimeout := *identity.BootstrapTimeout
		prevRetry := *identity.BootstrapRetry
		*identity.BootstrapTimeout = time.Second
		*identity.BootstrapRetry = time.Millisecond
		t.Cleanup(func() {
			*identity.BootstrapTimeout = prevTimeout
			*identity.BootstrapRetry = prevRetry
		})
		calls := 0
		store := &identitytest.Store{
			EnsurePlatformAdminAccountFunc: func(ctx context.Context, email, password string) error {
				calls++
				if calls < 3 {
					return identity.ErrNotFound
				}
				return nil
			},
		}
		if err := identity.EnsurePlatformAdmin(context.Background(), store); err != nil {
			t.Fatalf("error = %v", err)
		}
		if calls != 3 {
			t.Fatalf("calls = %d, want 3", calls)
		}
	})

	t.Run("retries connection refused then succeeds", func(t *testing.T) {
		t.Setenv("ADMIN_EMAIL", "admin@example.com")
		t.Setenv("ADMIN_PASSWORD", "change-me")
		prevTimeout := *identity.BootstrapTimeout
		prevRetry := *identity.BootstrapRetry
		*identity.BootstrapTimeout = time.Second
		*identity.BootstrapRetry = time.Millisecond
		t.Cleanup(func() {
			*identity.BootstrapTimeout = prevTimeout
			*identity.BootstrapRetry = prevRetry
		})
		calls := 0
		store := &identitytest.Store{
			EnsurePlatformAdminAccountFunc: func(ctx context.Context, email, password string) error {
				calls++
				if calls == 1 {
					return errors.New("dial tcp 127.0.0.1:80: connection refused")
				}
				return nil
			},
		}
		if err := identity.EnsurePlatformAdmin(context.Background(), store); err != nil {
			t.Fatalf("error = %v", err)
		}
		if calls != 2 {
			t.Fatalf("calls = %d, want 2", calls)
		}
	})

	t.Run("returns last retriable error after deadline", func(t *testing.T) {
		t.Setenv("ADMIN_EMAIL", "admin@example.com")
		t.Setenv("ADMIN_PASSWORD", "change-me")
		prevTimeout := *identity.BootstrapTimeout
		prevRetry := *identity.BootstrapRetry
		*identity.BootstrapTimeout = 0
		*identity.BootstrapRetry = time.Millisecond
		t.Cleanup(func() {
			*identity.BootstrapTimeout = prevTimeout
			*identity.BootstrapRetry = prevRetry
		})
		store := &identitytest.Store{
			EnsurePlatformAdminAccountFunc: func(ctx context.Context, email, password string) error {
				return identity.ErrNotFound
			},
		}
		if err := identity.EnsurePlatformAdmin(context.Background(), store); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("error = %v, want %v", err, identity.ErrNotFound)
		}
	})

	t.Run("returns context error when canceled during retry wait", func(t *testing.T) {
		t.Setenv("ADMIN_EMAIL", "admin@example.com")
		t.Setenv("ADMIN_PASSWORD", "change-me")
		prevTimeout := *identity.BootstrapTimeout
		prevRetry := *identity.BootstrapRetry
		*identity.BootstrapTimeout = time.Second
		*identity.BootstrapRetry = time.Hour
		t.Cleanup(func() {
			*identity.BootstrapTimeout = prevTimeout
			*identity.BootstrapRetry = prevRetry
		})
		ctx, cancel := context.WithCancel(context.Background())
		calls := 0
		store := &identitytest.Store{
			EnsurePlatformAdminAccountFunc: func(ctx context.Context, email, password string) error {
				calls++
				return identity.ErrNotFound
			},
		}
		time.AfterFunc(10*time.Millisecond, cancel)
		if err := identity.EnsurePlatformAdmin(ctx, store); !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want %v", err, context.Canceled)
		}
		if calls != 1 {
			t.Fatalf("calls = %d, want 1", calls)
		}
	})
}

type statusError struct {
	code int
	msg  string
}

func (e statusError) Error() string      { return e.msg }
func (e statusError) GetStatusCode() int { return e.code }

func TestIsRetriableBootError(t *testing.T) {
	if identity.IsRetriableBootError(nil) {
		t.Fatal("nil should not be retriable")
	}
	if identity.IsRetriableBootError(identity.ErrNotFound) {
		t.Fatal("ErrIdentityNotFound is handled separately, not via isRetriable")
	}
	if identity.IsRetriableBootError(errors.New("boom")) {
		t.Fatal("unknown errors should not be retriable")
	}
	if identity.IsRetriableBootError(statusError{code: http.StatusUnauthorized, msg: "unauthorized"}) {
		t.Fatal("non-5xx Appwrite errors should not be retriable")
	}
	for _, code := range []int{
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout,
	} {
		err := statusError{code: code, msg: http.StatusText(code)}
		if !identity.IsRetriableBootError(err) {
			t.Fatalf("status %d should be retriable", code)
		}
	}

	dnsErr := &net.DNSError{Err: "temporary failure", Name: "appwrite", IsTemporary: true}
	if !identity.IsRetriableBootError(dnsErr) {
		t.Fatal("DNSError should be retriable")
	}
	if !identity.IsRetriableBootError(fmt.Errorf("wrap: %w", dnsErr)) {
		t.Fatal("wrapped DNSError should be retriable")
	}

	opErr := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	if !identity.IsRetriableBootError(opErr) {
		t.Fatal("OpError should be retriable")
	}
	urlErr := &url.Error{Op: "Get", URL: "http://appwrite/v1", Err: opErr}
	if !identity.IsRetriableBootError(urlErr) {
		t.Fatal("url.Error wrapping OpError should be retriable")
	}
	badURL := &url.Error{Op: "Get", URL: "ftp://appwrite/v1", Err: errors.New("unsupported protocol scheme")}
	if identity.IsRetriableBootError(badURL) {
		t.Fatal("malformed endpoint url.Error should not be retriable")
	}

	for _, msg := range []string{
		"connection refused",
		"Connection Reset by peer",
		"i/o timeout",
		"no such host",
		"temporary failure in name resolution",
	} {
		if !identity.IsRetriableBootError(errors.New(msg)) {
			t.Fatalf("%q should be retriable", msg)
		}
	}
}

func TestJoinPlatformAdminErrorBranches(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()

	t.Run("current user lookup failure closes session", func(t *testing.T) {
		var deletedSecret string
		store := &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{}, errors.New("boom")
			},
			DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error {
				deletedSecret = sessionSecret
				return nil
			},
		}
		if _, err := identity.JoinPlatformAdmin(context.Background(), store, "acme", "http://attesta.local/invite/accept"); err == nil {
			t.Fatal("expected error")
		}
		if deletedSecret != "platform-session" {
			t.Fatalf("deletedSecret = %q", deletedSecret)
		}
	})

	t.Run("membership listing failure closes session", func(t *testing.T) {
		var deletedSecret string
		store := &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "platform-user", Email: "admin@example.com", Status: "active"}, nil
			},
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
				return nil, errors.New("boom")
			},
			DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error {
				deletedSecret = sessionSecret
				return nil
			},
		}
		if _, err := identity.JoinPlatformAdmin(context.Background(), store, "acme", "http://attesta.local/invite/accept"); err == nil {
			t.Fatal("expected error")
		}
		if deletedSecret != "platform-session" {
			t.Fatalf("deletedSecret = %q", deletedSecret)
		}
	})

	t.Run("promotion failure closes session", func(t *testing.T) {
		var deletedSecret string
		store := &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "platform-user", Email: "admin@example.com", Status: "active"}, nil
			},
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
				return []identity.Membership{{ID: "membership-admin", Email: "admin@example.com", Confirmed: true, IsOrgAdmin: false}}, nil
			},
			UpdateOrganizationMembershipAsAdminFunc: func(ctx context.Context, orgSlug, membershipID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
				return identity.Membership{}, errors.New("boom")
			},
			DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error {
				deletedSecret = sessionSecret
				return nil
			},
		}
		if _, err := identity.JoinPlatformAdmin(context.Background(), store, "acme", "http://attesta.local/invite/accept"); err == nil {
			t.Fatal("expected error")
		}
		if deletedSecret != "platform-session" {
			t.Fatalf("deletedSecret = %q", deletedSecret)
		}
	})

	t.Run("owner match by email returns session", func(t *testing.T) {
		store := &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "platform-user", Email: "admin@example.com", Status: "active"}, nil
			},
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
				return []identity.Membership{{ID: "membership-admin", Email: "admin@example.com", Confirmed: true, IsOrgAdmin: true}}, nil
			},
		}
		session, err := identity.JoinPlatformAdmin(context.Background(), store, "acme", "http://attesta.local/invite/accept")
		if err != nil {
			t.Fatalf("error = %v", err)
		}
		if session == nil || session.Secret != "platform-session" {
			t.Fatalf("session = %#v", session)
		}
	})

	t.Run("add membership by user id failure closes session", func(t *testing.T) {
		var deletedSecret string
		store := &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "platform-user", Email: "admin@example.com", Status: "active"}, nil
			},
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
				return nil, nil
			},
			AddOrganizationUserByIDAsAdminFunc: func(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
				return identity.Membership{}, errors.New("boom")
			},
			DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error {
				deletedSecret = sessionSecret
				return nil
			},
		}
		if _, err := identity.JoinPlatformAdmin(context.Background(), store, "acme", "http://attesta.local/invite/accept"); err == nil {
			t.Fatal("expected error")
		}
		if deletedSecret != "platform-session" {
			t.Fatalf("deletedSecret = %q", deletedSecret)
		}
	})

	t.Run("missing appwrite identity on current user closes session", func(t *testing.T) {
		var deletedSecret string
		store := &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{Status: "active"}, nil
			},
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
				return nil, nil
			},
			DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error {
				deletedSecret = sessionSecret
				return nil
			},
		}
		if _, err := identity.JoinPlatformAdmin(context.Background(), store, "acme", "http://attesta.local/invite/accept"); !errors.Is(err, identity.ErrUnauthorized) {
			t.Fatalf("error = %v", err)
		}
		if deletedSecret != "platform-session" {
			t.Fatalf("deletedSecret = %q", deletedSecret)
		}
	})
}

func TestJoinPlatformAdminAddsMembershipWhenMissing(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	var addedOrgSlug string
	var addedUserID string
	store := &identitytest.Store{
		CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
			return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
		},
		GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
			return identity.User{ID: "platform-user", Email: "admin@example.com", Status: "active"}, nil
		},
		ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
			return nil, nil
		},
		AddOrganizationUserByIDAsAdminFunc: func(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
			addedOrgSlug = orgSlug
			addedUserID = userID
			return identity.Membership{ID: "membership-admin", UserID: userID, Email: "admin@example.com", Confirmed: true, IsOrgAdmin: true}, nil
		},
	}

	session, err := identity.JoinPlatformAdmin(context.Background(), store, "acme", "http://attesta.local/invite/accept")

	if err != nil {
		t.Fatalf("JoinPlatformAdmin error: %v", err)
	}
	if session == nil || session.Secret != "platform-session" || addedOrgSlug != "acme" || addedUserID != "platform-user" {
		t.Fatalf("session=%#v addedOrgSlug=%q addedUserID=%q", session, addedOrgSlug, addedUserID)
	}
}

func TestJoinPlatformAdminFallsBackToEmailInviteWithoutUserID(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	var invitedEmail string
	store := &identitytest.Store{
		CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
			return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
		},
		GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
			return identity.User{Email: "admin@example.com", Status: "active"}, nil
		},
		ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
			return nil, nil
		},
		InviteOrganizationUserAsAdminFunc: func(ctx context.Context, orgSlug, email, redirectURL string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
			invitedEmail = email
			return identity.Membership{ID: "membership-admin", Email: email, Confirmed: true, IsOrgAdmin: true}, nil
		},
	}

	session, err := identity.JoinPlatformAdmin(context.Background(), store, "acme", "http://attesta.local/invite/accept")

	if err != nil {
		t.Fatalf("JoinPlatformAdmin error: %v", err)
	}
	if session == nil || session.Secret != "platform-session" || invitedEmail != "admin@example.com" {
		t.Fatalf("session=%#v invitedEmail=%q", session, invitedEmail)
	}
}

func TestJoinPlatformAdminPromotesMembershipWhenNeeded(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	var updatedMembershipID string
	store := &identitytest.Store{
		CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
			return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
		},
		GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
			return identity.User{ID: "platform-user", Email: "admin@example.com", Status: "active"}, nil
		},
		ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
			return []identity.Membership{{ID: "membership-admin", UserID: "platform-user", Email: "admin@example.com", Confirmed: true, IsOrgAdmin: false}}, nil
		},
		UpdateOrganizationMembershipAsAdminFunc: func(ctx context.Context, orgSlug, membershipID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
			updatedMembershipID = membershipID
			return identity.Membership{ID: membershipID, UserID: "platform-user", Email: "admin@example.com", Confirmed: true, IsOrgAdmin: true}, nil
		},
	}

	session, err := identity.JoinPlatformAdmin(context.Background(), store, "acme", "http://attesta.local/invite/accept")

	if err != nil {
		t.Fatalf("JoinPlatformAdmin error: %v", err)
	}
	if session == nil || session.Secret != "platform-session" || updatedMembershipID != "membership-admin" {
		t.Fatalf("session=%#v updatedMembershipID=%q", session, updatedMembershipID)
	}
}

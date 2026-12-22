package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestVisitorFromIdentity(t *testing.T) {
	now := time.Now().UTC()
	var forgotten []string
	guards := NewGuards(
		&identitytest.Store{
			DeleteSessionFunc: func(_ context.Context, secret string) error {
				forgotten = append(forgotten, secret)
				return nil
			},
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				if sessionSecret == "expired" {
					return identitytest.Session(sessionSecret, "user-1", now.Add(-time.Hour)), nil
				}
				return identitytest.Session(sessionSecret, "user-1", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "user-1", Email: "user@example.com", OrgSlug: "acme", RoleSlugs: []string{"qa-reviewer"}, Status: "active"}, nil
			},
		},
		nil, nil, func() time.Time { return now },
	)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "ok"})
	visitor, err := guards.Visitor(req)
	if err != nil {
		t.Fatalf("Visitor error: %v", err)
	}
	user, session := visitor.User, visitor.Session
	if session.Secret != "ok" || user.Email != "user@example.com" || user.OrgSlug != "acme" {
		t.Fatalf("user/session = %#v %#v", user, session)
	}

	expiredReq := httptest.NewRequest(http.MethodGet, "/", nil)
	expiredReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: "expired"})
	if _, err := guards.Visitor(expiredReq); !errors.Is(err, identity.ErrUnauthorized) {
		t.Fatalf("expired session error = %v", err)
	}
	if !slices.Equal(forgotten, []string{"expired"}) {
		t.Fatalf("identity was told to forget %q, want only the expired session", forgotten)
	}
}

func TestVisitorNeedsIdentity(t *testing.T) {
	guards := NewGuards(nil, nil, nil, time.Now)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	if _, err := guards.Visitor(req); !errors.Is(err, identity.ErrUnauthorized) {
		t.Fatalf("Visitor error = %v", err)
	}
}

func TestVisitorPropagatesIdentityLookupError(t *testing.T) {
	guards := NewGuards(
		&identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "user-1", time.Now().Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{}, errors.New("boom")
			},
		},
		nil, nil, time.Now,
	)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})

	_, err := guards.Visitor(req)

	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("Visitor error = %v, want boom", err)
	}
}

func TestSessionSecretFromRequest(t *testing.T) {
	if _, err := sessionSecretFromRequest(httptest.NewRequest(http.MethodGet, "/", nil)); err == nil {
		t.Fatal("expected missing cookie error")
	}
	reqEmpty := httptest.NewRequest(http.MethodGet, "/", nil)
	reqEmpty.AddCookie(&http.Cookie{Name: "attesta_session", Value: "   "})
	if _, err := sessionSecretFromRequest(reqEmpty); !errors.Is(err, identity.ErrUnauthorized) {
		t.Fatalf("empty cookie error = %v", err)
	}
}

func TestVisitorIsPlatformAdminFromSession(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	guards := NewGuards(nil, nil, nil, func() time.Time { return now })
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})

	visitor, err := guards.Visitor(req)
	if err != nil {
		t.Fatalf("Visitor error: %v", err)
	}
	user, session := visitor.User, visitor.Session
	if session.Secret != platformAdminSessionValue() {
		t.Fatalf("session secret = %q", session.Secret)
	}
	if !user.IsPlatformAdmin || user.Email != "admin@example.com" {
		t.Fatalf("user = %#v", user)
	}

	t.Setenv("ADMIN_PASSWORD", "changed")
	if visitor, err := guards.Visitor(req); err == nil {
		t.Fatalf("the cookie of the old password still signs in %#v", visitor.User)
	}
}

func TestSessionTTLDays(t *testing.T) {
	t.Setenv("SESSION_TTL_DAYS", "45")
	if got := sessionTTLDays(); got != 45 {
		t.Fatalf("sessionTTLDays = %d, want 45", got)
	}

	t.Setenv("SESSION_TTL_DAYS", "0")
	if got := sessionTTLDays(); got != 30 {
		t.Fatalf("sessionTTLDays zero = %d, want 30", got)
	}

	t.Setenv("SESSION_TTL_DAYS", "-5")
	if got := sessionTTLDays(); got != 30 {
		t.Fatalf("sessionTTLDays below zero = %d, want 30", got)
	}
}

func TestCookieAndPlatformAdminHelpers(t *testing.T) {
	t.Run("should secure cookie from env forwarded proto and tls", func(t *testing.T) {
		t.Setenv("COOKIE_SECURE", "true")
		req := httptest.NewRequest(http.MethodGet, "http://attesta.local/", nil)
		if !page.SecureCookie(req) {
			t.Fatal("expected secure cookie from env")
		}

		t.Setenv("COOKIE_SECURE", "false")
		req = httptest.NewRequest(http.MethodGet, "http://attesta.local/", nil)
		req.Header.Set("X-Forwarded-Proto", "https")
		if !page.SecureCookie(req) {
			t.Fatal("expected secure cookie from forwarded proto")
		}

		req = httptest.NewRequest(http.MethodGet, "https://attesta.local/", nil)
		if !page.SecureCookie(req) {
			t.Fatal("expected secure cookie from tls request")
		}
	})

	t.Run("platform admin helpers require credentials", func(t *testing.T) {
		t.Setenv("ADMIN_EMAIL", "")
		t.Setenv("ADMIN_PASSWORD", "")
		if user := platformAdminAccountUser(); user != nil {
			t.Fatalf("platformAdminAccountUser = %#v, want nil", user)
		}
		guards := NewGuards(nil, nil, nil, time.Now)
		if visitor, err := guards.platformAdminVisitor(); err == nil || visitor.Session != nil || visitor.User != nil {
			t.Fatalf("platformAdminVisitor = %#v %v", visitor, err)
		}
		rec := httptest.NewRecorder()
		if err := guards.StartPlatformAdminSession(rec, httptest.NewRequest(http.MethodPost, "/login", nil)); err == nil || len(rec.Result().Cookies()) > 0 {
			t.Fatalf("StartPlatformAdminSession = %v, cookies %v", err, rec.Result().Cookies())
		}
	})

	t.Run("platform admin helpers derive session and user", func(t *testing.T) {
		t.Setenv("ADMIN_EMAIL", "ADMIN@EXAMPLE.COM")
		t.Setenv("ADMIN_PASSWORD", "change-me")
		now := time.Date(2026, time.March, 24, 9, 0, 0, 0, time.UTC)
		guards := NewGuards(nil, nil, nil, func() time.Time { return now })
		user := platformAdminAccountUser()
		if user == nil || user.Email != "admin@example.com" || !user.IsPlatformAdmin {
			t.Fatalf("platformAdminAccountUser = %#v", user)
		}
		visitor, err := guards.platformAdminVisitor()
		if err != nil {
			t.Fatalf("platformAdminVisitor: %v", err)
		}
		session := visitor.Session
		if session.Secret != platformAdminSessionValue() || session.UserID != platformAdminUserID() || visitor.User.Email != user.Email {
			t.Fatalf("platformAdminVisitor = %#v %#v", session, visitor.User)
		}
		if want := now.AddDate(0, 0, 30); !session.ExpiresAt.Equal(want) {
			t.Fatalf("session ends %v, want %v", session.ExpiresAt, want)
		}
	})
}

func TestSessionCookieNameIsPortScoped(t *testing.T) {
	reqA := httptest.NewRequest(http.MethodGet, "http://localhost:3000/", nil)
	reqB := httptest.NewRequest(http.MethodGet, "http://localhost:15383/", nil)
	reqBare := httptest.NewRequest(http.MethodGet, "https://attesta.example/", nil)

	if got, want := sessionCookieName(reqA), "attesta_session_3000"; got != want {
		t.Fatalf("port 3000 cookie name = %q, want %q", got, want)
	}
	if got, want := sessionCookieName(reqB), "attesta_session_15383"; got != want {
		t.Fatalf("port 15383 cookie name = %q, want %q", got, want)
	}
	if sessionCookieName(reqA) == sessionCookieName(reqB) {
		t.Fatal("expected distinct cookie names for distinct localhost ports")
	}
	if got, want := sessionCookieName(reqBare), "attesta_session"; got != want {
		t.Fatalf("host-only cookie name = %q, want %q", got, want)
	}
}

func TestEndSessionSignsOutEvenWhenIdentityFails(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	for _, tc := range []struct {
		name, cookie string
		forgotten    []string
	}{
		{"signed in", "session-1", []string{"session-1"}},
		{"Platform Admin, unknown to identity", platformAdminSessionValue(), nil},
		{"signed out", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var forgotten []string
			guards := NewGuards(&identitytest.Store{DeleteSessionFunc: func(_ context.Context, secret string) error {
				forgotten = append(forgotten, secret)
				return errors.New("down")
			}}, nil, nil, time.Now)
			req := httptest.NewRequest(http.MethodPost, "http://localhost:3000/logout", nil)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: "attesta_session_3000", Value: tc.cookie})
			}
			rec := httptest.NewRecorder()
			guards.EndSession(rec, req)
			if !slices.Equal(forgotten, tc.forgotten) {
				t.Errorf("identity was told to forget %q, want %q", forgotten, tc.forgotten)
			}
			var cleared []string
			for _, cookie := range rec.Result().Cookies() {
				if cookie.Value == "" && cookie.MaxAge < 0 {
					cleared = append(cleared, cookie.Name)
				}
			}
			if want := []string{"attesta_session_3000", "attesta_session"}; !slices.Equal(cleared, want) {
				t.Errorf("cleared %q, want %q", cleared, want)
			}
		})
	}
}

func TestBoolEnvOr(t *testing.T) {
	for _, tc := range []struct {
		value          string
		fallback, want bool
	}{
		{"true", false, true},
		{"off", true, false},
		{"not-a-bool", true, true},
	} {
		t.Setenv("FLAG_BOOL_ENV", tc.value)
		if got := boolEnvOr("FLAG_BOOL_ENV", tc.fallback); got != tc.want {
			t.Errorf("%q = %v, want %v", tc.value, got, tc.want)
		}
	}
}

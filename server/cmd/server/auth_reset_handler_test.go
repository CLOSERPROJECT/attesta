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
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func resetTemplates() string {
	return `
{{define "layout.html"}}{{if eq .Body "reset_request_body"}}{{template "reset_request_body" .}}{{else if eq .Body "reset_set_body"}}{{template "reset_set_body" .}}{{end}}{{end}}
{{define "reset_request_body"}}RESET_REQUEST{{if .Confirmation}} {{.Confirmation}}{{end}}{{if .ErrorKey}} {{.ErrorKey}}{{end}}{{end}}
{{define "reset_request.html"}}{{template "layout.html" .}}{{end}}
{{define "reset_set_body"}}RESET_SET{{if .ErrorKey}} {{.ErrorKey}}{{end}}{{end}}
{{define "reset_set.html"}}{{template "layout.html" .}}{{end}}
`
}

func invitePasswordTemplates() string {
	return `
{{define "layout.html"}}{{if eq .Body "invite_body"}}{{template "invite_body" .}}{{end}}{{end}}
{{define "invite_body"}}INVITE_PASSWORD{{if .ErrorKey}} {{.ErrorKey}}{{end}}{{end}}
{{define "invite.html"}}{{template "layout.html" .}}{{end}}
`
}

func TestHandleResetRequestTriggersRecovery(t *testing.T) {
	var recoveryEmail string
	var recoveryURL string
	server := &Server{
		identity: &identitytest.Store{
			CreateRecoveryFunc: func(ctx context.Context, email, redirectURL string) error {
				recoveryEmail = email
				recoveryURL = redirectURL
				return nil
			},
		},
		site: pagetest.SiteOf(resetTemplates()),
		now:  time.Now,
	}

	req := httptest.NewRequest(http.MethodPost, "/reset", strings.NewReader("email=user%40example.com"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Host = "attesta.local"
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if recoveryEmail != "user@example.com" {
		t.Fatalf("recovery email = %q", recoveryEmail)
	}
	if recoveryURL != "http://attesta.local/reset/confirm" {
		t.Fatalf("recovery url = %q, want http://attesta.local/reset/confirm", recoveryURL)
	}
	if rec.Header().Get("Location") != "/reset?notice=reset_notice_request_sent" {
		t.Fatalf("location = %q, want reset notice redirect", rec.Header().Get("Location"))
	}
}

func TestHandleResetRequestGetShowsConfirmation(t *testing.T) {
	server := &Server{
		site: testSite(t),
		now:  time.Now,
	}

	req := httptest.NewRequest(http.MethodGet, "/reset?notice=reset_notice_request_sent", nil)
	req.AddCookie(&http.Cookie{Name: localeCookie, Value: "en"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	want := loadTestCatalogs(t)["en"].T("reset_notice_request_sent")
	if !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestHandleInvitePasswordUpdatesCurrentPassword(t *testing.T) {
	now := time.Date(2026, 2, 27, 10, 0, 0, 0, time.UTC)
	var updatedSecret string
	var updatedPassword string
	server := &Server{
		identity: &identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "user-1", now.Add(24*time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "user-1", Email: "invitee@example.com", OrgSlug: "acme", PasswordSet: false}, nil
			},
			UpdateCurrentPasswordFunc: func(ctx context.Context, sessionSecret, password string) error {
				updatedSecret = sessionSecret
				updatedPassword = password
				return nil
			},
		},
		site:        pagetest.SiteOf(invitePasswordTemplates()),
		now:         func() time.Time { return now },
		enforceAuth: true,
	}

	req := httptest.NewRequest(http.MethodPost, "/invite/password", strings.NewReader("password=this-is-strong-enough&confirm_password=this-is-strong-enough"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "invite-session"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if rec.Header().Get("Location") != page.HomePath {
		t.Fatalf("location = %q, want %s", rec.Header().Get("Location"), page.HomePath)
	}
	if updatedSecret != "invite-session" || updatedPassword != "this-is-strong-enough" {
		t.Fatalf("updated = %q/%q", updatedSecret, updatedPassword)
	}
}

func TestHandleInvitePasswordBranches(t *testing.T) {
	now := time.Date(2026, 2, 27, 10, 0, 0, 0, time.UTC)
	baseServer := func(identity *identitytest.Store) *Server {
		return &Server{
			identity:    identity,
			site:        pagetest.SiteOf(invitePasswordTemplates()),
			now:         func() time.Time { return now },
			enforceAuth: true,
		}
	}

	t.Run("get renders form", func(t *testing.T) {
		server := baseServer(&identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "user-1", now.Add(24*time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "user-1", Email: "invitee@example.com", OrgSlug: "acme", PasswordSet: false}, nil
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/invite/password", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "invite-session"})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "INVITE_PASSWORD") {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("password mismatch", func(t *testing.T) {
		server := baseServer(&identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "user-1", now.Add(24*time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "user-1", Email: "invitee@example.com", OrgSlug: "acme", PasswordSet: false}, nil
			},
		})
		req := httptest.NewRequest(http.MethodPost, "/invite/password", strings.NewReader("password=one&confirm_password=two"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "invite-session"})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invite_error_password_mismatch") {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("update password failure", func(t *testing.T) {
		server := baseServer(&identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "user-1", now.Add(24*time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "user-1", Email: "invitee@example.com", OrgSlug: "acme", PasswordSet: false}, nil
			},
			UpdateCurrentPasswordFunc: func(ctx context.Context, sessionSecret, password string) error {
				return errors.New("boom")
			},
		})
		req := httptest.NewRequest(http.MethodPost, "/invite/password", strings.NewReader("password=this-is-strong-enough&confirm_password=this-is-strong-enough"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "invite-session"})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		server := baseServer(&identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "user-1", now.Add(24*time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "user-1", Email: "invitee@example.com", OrgSlug: "acme", PasswordSet: false}, nil
			},
		})
		req := httptest.NewRequest(http.MethodPut, "/invite/password", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "invite-session"})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})

	t.Run("identity missing", func(t *testing.T) {
		server := &Server{site: pagetest.SiteOf(invitePasswordTemplates()), now: func() time.Time { return now }, enforceAuth: true}
		req := httptest.NewRequest(http.MethodGet, "/invite/password", nil)
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/login") {
			t.Fatalf("response = %d %q, want the login page", rec.Code, rec.Header().Get("Location"))
		}
	})

	t.Run("unauthenticated redirects", func(t *testing.T) {
		server := baseServer(&identitytest.Store{})
		req := httptest.NewRequest(http.MethodGet, "/invite/password", nil)
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
		}
	})

	t.Run("short password", func(t *testing.T) {
		server := baseServer(&identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "user-1", now.Add(24*time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "user-1", Email: "invitee@example.com", OrgSlug: "acme", PasswordSet: false}, nil
			},
		})
		req := httptest.NewRequest(http.MethodPost, "/invite/password", strings.NewReader("password=short&confirm_password=short"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "invite-session"})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "auth_error_password_min_length") {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})
}

func TestHandleResetConfirmCompletesRecovery(t *testing.T) {
	var completedUserID string
	var completedSecret string
	var completedPassword string
	var establishedUserID string
	var establishedVerified bool
	server := &Server{
		identity: &identitytest.Store{
			CompleteRecoveryFunc: func(ctx context.Context, userID, secret, password string) error {
				completedUserID = userID
				completedSecret = secret
				completedPassword = password
				return nil
			},
			UpdateEmailVerificationFunc: func(ctx context.Context, userID string, verified bool) error {
				establishedUserID = userID
				establishedVerified = verified
				return nil
			},
		},
		site: pagetest.SiteOf(resetTemplates()),
		now:  time.Now,
	}

	req := httptest.NewRequest(http.MethodPost, "/reset/confirm?userId=user-1&secret=secret-1", strings.NewReader("password=this-is-strong-enough&confirm_password=this-is-strong-enough"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if rec.Header().Get("Location") != "/login?notice=login_notice_password_reset_success" {
		t.Fatalf("location = %q, want login notice redirect", rec.Header().Get("Location"))
	}
	if completedUserID != "user-1" || completedSecret != "secret-1" || completedPassword != "this-is-strong-enough" {
		t.Fatalf("completed = %q/%q/%q", completedUserID, completedSecret, completedPassword)
	}
	if establishedUserID != "user-1" || !establishedVerified {
		t.Fatalf("EstablishFromMailboxProof = %q/%v, want user-1/true", establishedUserID, establishedVerified)
	}
}

func TestHandleResetSetBranches(t *testing.T) {
	t.Run("confirm get renders form", func(t *testing.T) {
		server := &Server{identity: &identitytest.Store{}, site: pagetest.SiteOf(resetTemplates()), now: time.Now}
		req := httptest.NewRequest(http.MethodGet, "/reset/confirm?userId=user-1&secret=secret-1", nil)
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if !strings.Contains(rec.Body.String(), "RESET_SET") {
			t.Fatalf("body = %q", rec.Body.String())
		}
	})

	t.Run("missing params", func(t *testing.T) {
		server := &Server{identity: &identitytest.Store{}, site: pagetest.SiteOf(resetTemplates()), now: time.Now}
		req := httptest.NewRequest(http.MethodGet, "/reset/confirm?userId=user-1", nil)
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})

	t.Run("short password", func(t *testing.T) {
		server := &Server{identity: &identitytest.Store{}, site: pagetest.SiteOf(resetTemplates()), now: time.Now}
		req := httptest.NewRequest(http.MethodPost, "/reset/confirm?userId=user-1&secret=secret-1", strings.NewReader("password=short&confirm_password=short"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})

	t.Run("password mismatch", func(t *testing.T) {
		cats := loadTestCatalogs(t)
		server := &Server{
			identity: &identitytest.Store{},
			site:     testSite(t),
			now:      time.Now,
		}
		req := httptest.NewRequest(http.MethodPost, "/reset/confirm?userId=user-1&secret=secret-1", strings.NewReader("password=one&confirm_password=two"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		want := cats[defaultLocale].T("reset_set_error_password_mismatch")
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		server := &Server{identity: &identitytest.Store{}, site: pagetest.SiteOf(resetTemplates()), now: time.Now}
		req := httptest.NewRequest(http.MethodPut, "/reset/confirm?userId=user-1&secret=secret-1", nil)
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})

	t.Run("completion failure", func(t *testing.T) {
		server := &Server{
			identity: &identitytest.Store{
				CompleteRecoveryFunc: func(ctx context.Context, userID, secret, password string) error {
					return errors.New("boom")
				},
			},
			site: pagetest.SiteOf(resetTemplates()),
			now:  time.Now,
		}
		req := httptest.NewRequest(http.MethodPost, "/reset/confirm?userId=user-1&secret=secret-1", strings.NewReader("password=this-is-strong-enough&confirm_password=this-is-strong-enough"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
	})

	t.Run("establish failure fails closed", func(t *testing.T) {
		server := &Server{
			identity: &identitytest.Store{
				CompleteRecoveryFunc: func(ctx context.Context, userID, secret, password string) error {
					return nil
				},
				UpdateEmailVerificationFunc: func(ctx context.Context, userID string, verified bool) error {
					return errors.New("establish boom")
				},
			},
			site: pagetest.SiteOf(resetTemplates()),
			now:  time.Now,
		}
		req := httptest.NewRequest(http.MethodPost, "/reset/confirm?userId=user-1&secret=secret-1", strings.NewReader("password=this-is-strong-enough&confirm_password=this-is-strong-enough"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
		if loc := rec.Header().Get("Location"); loc != "" {
			t.Fatalf("location = %q, want no login redirect when Establish fails", loc)
		}
	})

	t.Run("legacy reset path removed", func(t *testing.T) {
		server := &Server{identity: &identitytest.Store{}, site: pagetest.SiteOf(resetTemplates()), now: time.Now}
		req := httptest.NewRequest(http.MethodGet, "/reset/legacy-token", nil)
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})
}

func TestHandleResetPageHidesAdminTopbarLinks(t *testing.T) {
	server := &Server{
		store: taxonomy.NewMemoryStore(),
		site:  testSite(t),
	}

	req := httptest.NewRequest(http.MethodGet, "/reset", nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if strings.Contains(body, `href="/admin"`) || strings.Contains(body, `href="/admin/organizations"`) || strings.Contains(body, `href="/my/organization/profile"`) {
		t.Fatalf("expected reset page without admin nav links, got %q", body)
	}
}

func TestHandleResetRequestMethodNotAllowed(t *testing.T) {
	server := &Server{identity: &identitytest.Store{}, site: pagetest.SiteOf(resetTemplates()), now: time.Now}
	req := httptest.NewRequest(http.MethodPut, "/reset", nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestHandleResetRequestInvalidForm(t *testing.T) {
	server := &Server{identity: &identitytest.Store{}, site: pagetest.SiteOf(resetTemplates()), now: time.Now}
	req := httptest.NewRequest(http.MethodPost, "/reset", strings.NewReader("%zz"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestHandleResetRequestAdditionalBranches(t *testing.T) {
	t.Run("missing identity redirects to neutral notice", func(t *testing.T) {
		server := &Server{
			identity: &identitytest.Store{
				CreateRecoveryFunc: func(ctx context.Context, email, redirectURL string) error {
					return identity.ErrNotFound
				},
			},
			site: pagetest.SiteOf(resetTemplates()),
			now:  time.Now,
		}
		req := httptest.NewRequest(http.MethodPost, "/reset", strings.NewReader("email=missing%40example.com"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
		}
		if rec.Header().Get("Location") != "/reset?notice=reset_notice_request_sent" {
			t.Fatalf("location = %q, want reset notice redirect", rec.Header().Get("Location"))
		}
	})

	t.Run("recovery failure renders error", func(t *testing.T) {
		server := &Server{
			identity: &identitytest.Store{
				CreateRecoveryFunc: func(ctx context.Context, email, redirectURL string) error {
					return errors.New("boom")
				},
			},
			site: pagetest.SiteOf(resetTemplates()),
			now:  time.Now,
		}
		req := httptest.NewRequest(http.MethodPost, "/reset", strings.NewReader("email=user%40example.com"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadGateway)
		}
		if !strings.Contains(rec.Body.String(), "reset_request_error_send_failed") {
			t.Fatalf("body = %q", rec.Body.String())
		}
	})
}

func TestHandleResetConfirmAdditionalBranches(t *testing.T) {
	t.Run("identity missing", func(t *testing.T) {
		server := &Server{site: pagetest.SiteOf(resetTemplates()), now: time.Now}
		req := httptest.NewRequest(http.MethodGet, "/reset/confirm?userId=user-1&secret=secret-1", nil)
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("invalid post form", func(t *testing.T) {
		server := &Server{identity: &identitytest.Store{}, site: pagetest.SiteOf(resetTemplates()), now: time.Now}
		req := httptest.NewRequest(http.MethodPost, "/reset/confirm?userId=user-1&secret=secret-1", strings.NewReader("%zz"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})
}

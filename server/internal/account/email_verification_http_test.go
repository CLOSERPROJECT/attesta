package account

// Email verification HTTP handler tests (waiting path, confirm, gate helpers).

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
)

func emailVerificationTemplates() string {
	return `
{{define "layout.html"}}{{if eq .Body "verify_email_body"}}{{template "verify_email_body" .}}{{else if eq .Body "home_picker_body"}}HOME{{end}}{{end}}
{{define "verify_email_body"}}VERIFY_EMAIL {{.Email}}{{if .Confirmation}} {{.Confirmation}}{{end}}{{if .ErrorKey}} {{.ErrorKey}}{{end}}{{if .ResendDisabled}} RESEND_DISABLED{{end}}{{if .ResendAvailableAt}} RESEND_AT={{.ResendAvailableAt}}{{end}}{{if .ResendRemainingSeconds}} RESEND_IN={{.ResendRemainingSeconds}}{{end}}{{end}}
{{define "verify_email.html"}}{{template "layout.html" .}}{{end}}
{{define "home.html"}}{{template "layout.html" .}}{{end}}
{{define "home_picker_body"}}HOME{{end}}
`
}

func TestEmailVerificationWaitingPathRenders(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-waiting"
	identity := accesstest.PeopleAsGiven(now, map[string]access.User{
		sessionID: {
			IdentityUserID: "user-1",
			Email:          "waiting@example.com",
			Status:         "active",
			EmailVerified:  false,
		},
	})
	server := &testArea{
		identity: identity,
		site:     pagetest.SiteOf(emailVerificationTemplates()),
		now:      func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, page.VerifyEmailPath, nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "VERIFY_EMAIL") || !strings.Contains(body, "waiting@example.com") {
		t.Fatalf("body = %q", body)
	}
	if strings.Contains(body, "RESEND_DISABLED") {
		t.Fatalf("expected resend enabled without cooldown cookie, body = %q", body)
	}
}

func TestEmailVerificationWaitingPathRendersResendCooldown(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-waiting-cooldown"
	identity := accesstest.PeopleAsGiven(now, map[string]access.User{
		sessionID: {
			IdentityUserID: "user-1",
			Email:          "waiting@example.com",
			Status:         "active",
			EmailVerified:  false,
		},
	})
	server := &testArea{
		identity: identity,
		site:     pagetest.SiteOf(emailVerificationTemplates()),
		now:      func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, page.VerifyEmailPath, nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	req.AddCookie(&http.Cookie{
		Name:  emailVerificationResendCookie,
		Value: strconv.FormatInt(now.Add(-30*time.Second).Unix(), 10),
	})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	wantAt := now.Add(30 * time.Second).Unix()
	for _, want := range []string{
		"RESEND_DISABLED",
		"RESEND_AT=" + strconv.FormatInt(wantAt, 10),
		"RESEND_IN=30",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in body = %q", want, body)
		}
	}
}

func TestEmailVerificationConfirmSuccess(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	completeCalled := false
	server := &testArea{
		identity: &identitytest.Store{
			GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
				return identity.User{ID: userID, Email: "user@example.com", EmailVerified: false}, nil
			},
			CompleteEmailVerificationFunc: func(_ context.Context, userID, secret string) error {
				completeCalled = true
				if userID != "user-1" || secret != "secret-1" {
					t.Fatalf("CompleteEmailVerification args = %q %q", userID, secret)
				}
				return nil
			},
		},
		site: pagetest.SiteOf(emailVerificationTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, emailVerificationConfirmPath()+"?userId=user-1&secret=secret-1", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if loc := rec.Header().Get("Location"); loc != page.WithNotice(page.OnboardingPath, "home_notice_email_verified") {
		t.Fatalf("location = %q, want %s", loc, page.WithNotice(page.OnboardingPath, "home_notice_email_verified"))
	}
	if !completeCalled {
		t.Fatal("expected CompleteEmailVerification to be called")
	}
}

func TestEmailVerificationConfirmSuccessAffiliatedGoesHome(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	server := &testArea{
		identity: &identitytest.Store{
			GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
				return identity.User{ID: userID, Email: "member@example.com", OrgSlug: "acme", EmailVerified: false}, nil
			},
			CompleteEmailVerificationFunc: func(_ context.Context, userID, secret string) error {
				return nil
			},
		},
		site: pagetest.SiteOf(emailVerificationTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, emailVerificationConfirmPath()+"?userId=user-1&secret=secret-1", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	want := page.WithNotice(page.HomePath, "home_notice_email_verified")
	if loc := rec.Header().Get("Location"); loc != want {
		t.Fatalf("location = %q, want %s", loc, want)
	}
}

func TestVerifyRedirectURL(t *testing.T) {
	t.Setenv("PUBLIC_BASE_URL", "")
	req := httptest.NewRequest(http.MethodGet, "http://attesta.local/", nil)
	if got := (&testArea{site: pagetest.SiteOf("")}).pages().verifyRedirectURL(req); got != "http://attesta.local/verify/confirm" {
		t.Fatalf("verifyRedirectURL = %q", got)
	}
	t.Setenv("PUBLIC_BASE_URL", "https://app.example")
	if got := (&testArea{site: pagetest.SiteOf("")}).pages().verifyRedirectURL(req); got != "https://app.example/verify/confirm" {
		t.Fatalf("configured verify redirect = %q", got)
	}
}

func TestEmailVerificationWaitingAlreadyVerifiedRedirects(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name    string
		user    access.User
		wantLoc string
	}{
		{
			name: "unaffiliated goes onboarding",
			user: access.User{
				IdentityUserID: "user-1",
				Email:          "verified@example.com",
				Status:         "active",
				EmailVerified:  true,
			},
			wantLoc: page.OnboardingPath,
		},
		{
			name: "affiliated goes home",
			user: access.User{
				IdentityUserID: "user-2",
				Email:          "member@example.com",
				OrgSlug:        "acme",
				Status:         "active",
				EmailVerified:  true,
			},
			wantLoc: page.HomePath,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sessionID := "session-" + tc.name
			server := &testArea{
				identity: accesstest.People(now, map[string]access.User{sessionID: tc.user}),
				site:     pagetest.SiteOf(emailVerificationTemplates()),
				now:      func() time.Time { return now },
			}
			req := httptest.NewRequest(http.MethodGet, page.VerifyEmailPath, nil)
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
			rec := httptest.NewRecorder()
			server.ServeHTTP(rec, req)
			if rec.Code != http.StatusSeeOther {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
			}
			if loc := rec.Header().Get("Location"); loc != tc.wantLoc {
				t.Fatalf("location = %q, want %s", loc, tc.wantLoc)
			}
		})
	}
}

func TestEmailVerificationWaitingResendSuccess(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-resend-ok"
	startCalled := false
	identity := accesstest.PeopleAsGiven(now, map[string]access.User{
		sessionID: {
			IdentityUserID: "user-1",
			Email:          "waiting@example.com",
			Status:         "active",
			EmailVerified:  false,
		},
	})
	identity.CreateEmailVerificationFunc = func(_ context.Context, sessionSecret, redirectURL string) error {
		startCalled = true
		if sessionSecret != sessionID {
			t.Fatalf("sessionSecret = %q", sessionSecret)
		}
		if !strings.Contains(redirectURL, emailVerificationConfirmPath()) {
			t.Fatalf("redirectURL = %q", redirectURL)
		}
		return nil
	}
	server := &testArea{
		identity: identity,
		site:     pagetest.SiteOf(emailVerificationTemplates()),
		now:      func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, page.VerifyEmailPath, strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	want := page.VerifyEmailPath + "?notice=" + url.QueryEscape("verify_notice_sent")
	if loc := rec.Header().Get("Location"); loc != want {
		t.Fatalf("location = %q, want %s", loc, want)
	}
	if !startCalled {
		t.Fatal("expected CreateEmailVerification to be called")
	}
	foundCookie := false
	for _, c := range rec.Result().Cookies() {
		if c.Name == emailVerificationResendCookie {
			foundCookie = true
			if c.Value != strconv.FormatInt(now.Unix(), 10) {
				t.Fatalf("resend cookie = %q", c.Value)
			}
		}
	}
	if !foundCookie {
		t.Fatal("expected resend cooldown cookie")
	}
}

func TestEmailVerificationWaitingResendCooldown(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-resend-wait"
	startCalled := false
	identity := accesstest.PeopleAsGiven(now, map[string]access.User{
		sessionID: {
			IdentityUserID: "user-1",
			Email:          "waiting@example.com",
			Status:         "active",
			EmailVerified:  false,
		},
	})
	identity.CreateEmailVerificationFunc = func(context.Context, string, string) error {
		startCalled = true
		return nil
	}
	server := &testArea{
		identity: identity,
		site:     pagetest.SiteOf(emailVerificationTemplates()),
		now:      func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, page.VerifyEmailPath, strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	req.AddCookie(&http.Cookie{Name: "PARAGLIDE_LOCALE", Value: "en"})
	req.AddCookie(&http.Cookie{
		Name:  emailVerificationResendCookie,
		Value: strconv.FormatInt(now.Add(-30*time.Second).Unix(), 10),
	})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "verify_notice_resend_wait") {
		t.Fatalf("body = %q, want error key verify_notice_resend_wait", body)
	}
	if startCalled {
		t.Fatal("did not expect CreateEmailVerification during cooldown")
	}
}

func TestEmailVerificationWaitingResendFailure(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-resend-fail"
	identity := accesstest.PeopleAsGiven(now, map[string]access.User{
		sessionID: {
			IdentityUserID: "user-1",
			Email:          "waiting@example.com",
			Status:         "active",
			EmailVerified:  false,
		},
	})
	identity.CreateEmailVerificationFunc = func(context.Context, string, string) error {
		return errors.New("send failed")
	}
	server := &testArea{
		identity: identity,
		site:     pagetest.SiteOf(emailVerificationTemplates()),
		now:      func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, page.VerifyEmailPath, strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	req.AddCookie(&http.Cookie{Name: "PARAGLIDE_LOCALE", Value: "en"})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "verify_notice_send_failed") {
		t.Fatalf("body = %q, want error key verify_notice_send_failed", body)
	}
}

func TestEmailVerificationWaitingMethodNotAllowed(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-method"
	server := &testArea{
		identity: accesstest.PeopleAsGiven(now, map[string]access.User{
			sessionID: {
				IdentityUserID: "user-1",
				Email:          "waiting@example.com",
				Status:         "active",
				EmailVerified:  false,
			},
		}),
		site: pagetest.SiteOf(emailVerificationTemplates()),
		now:  func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodPut, page.VerifyEmailPath, nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestEmailVerificationWaitingGETShowsNoticeAndCooldown(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-notice"
	server := &testArea{
		site: pagetest.Site(t),
		identity: accesstest.PeopleAsGiven(now, map[string]access.User{
			sessionID: {
				IdentityUserID: "user-1",
				Email:          "waiting@example.com",
				Status:         "active",
				EmailVerified:  false,
			},
		}),
		now: func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodGet, page.VerifyEmailPath+"?notice="+url.QueryEscape("verify_notice_sent"), nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	req.AddCookie(&http.Cookie{Name: "PARAGLIDE_LOCALE", Value: "en"})
	req.AddCookie(&http.Cookie{
		Name:  emailVerificationResendCookie,
		Value: strconv.FormatInt(now.Unix(), 10),
	})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	want := pagetest.Visitor{Site: pagetest.Site(t), Language: "en"}.T("verify_notice_sent")
	if !strings.Contains(body, want) {
		t.Fatalf("missing confirmation in body = %q", body)
	}
	if !strings.Contains(body, `data-resend-cooldown`) || !strings.Contains(body, "disabled") {
		t.Fatalf("expected resend cooldown disabled in body = %q", body)
	}
}

func TestEmailVerificationConfirmFailurePaths(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	failedNotice := url.QueryEscape("verify_notice_failed")

	t.Run("missing params redirects to login", func(t *testing.T) {
		server := &testArea{
			identity: &identitytest.Store{},
			now:      func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, emailVerificationConfirmPath(), nil)
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d", rec.Code)
		}
		want := "/login?notice=" + failedNotice
		if loc := rec.Header().Get("Location"); loc != want {
			t.Fatalf("location = %q, want %s", loc, want)
		}
	})

	t.Run("logged in failure goes to waiting", func(t *testing.T) {
		sessionID := "session-fail-logged-in"
		server := &testArea{
			identity: accesstest.PeopleAsGiven(now, map[string]access.User{
				sessionID: {
					IdentityUserID: "user-1",
					Email:          "waiting@example.com",
					Status:         "active",
					EmailVerified:  false,
				},
			}),
			now: func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, emailVerificationConfirmPath()+"?userId=user-1", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d", rec.Code)
		}
		want := page.VerifyEmailPath + "?notice=" + failedNotice
		if loc := rec.Header().Get("Location"); loc != want {
			t.Fatalf("location = %q, want %s", loc, want)
		}
	})

	t.Run("complete error redirects to login", func(t *testing.T) {
		server := &testArea{
			identity: &identitytest.Store{
				GetUserByIDFunc: func(context.Context, string) (identity.User, error) {
					return identity.User{ID: "user-1", EmailVerified: false}, nil
				},
				CompleteEmailVerificationFunc: func(context.Context, string, string) error {
					return errors.New("bad secret")
				},
			},
			now: func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, emailVerificationConfirmPath()+"?userId=user-1&secret=bad", nil)
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d", rec.Code)
		}
		want := "/login?notice=" + failedNotice
		if loc := rec.Header().Get("Location"); loc != want {
			t.Fatalf("location = %q, want %s", loc, want)
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		server := &testArea{identity: &identitytest.Store{}}
		req := httptest.NewRequest(http.MethodPost, emailVerificationConfirmPath(), nil)
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d", rec.Code)
		}
	})

	t.Run("nil identity not found", func(t *testing.T) {
		server := &testArea{}
		req := httptest.NewRequest(http.MethodGet, emailVerificationConfirmPath()+"?userId=u&secret=s", nil)
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d", rec.Code)
		}
	})
}

func TestEmailVerificationResendTooSoonEdges(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	server := &testArea{now: func() time.Time { return now }}

	noCookie := httptest.NewRequest(http.MethodGet, "/", nil)
	if server.pages().emailVerificationResendTooSoon(noCookie) {
		t.Fatal("no cookie should not be too soon")
	}

	bad := httptest.NewRequest(http.MethodGet, "/", nil)
	bad.AddCookie(&http.Cookie{Name: emailVerificationResendCookie, Value: "not-a-number"})
	if server.pages().emailVerificationResendTooSoon(bad) {
		t.Fatal("invalid cookie should not be too soon")
	}

	expired := httptest.NewRequest(http.MethodGet, "/", nil)
	expired.AddCookie(&http.Cookie{
		Name:  emailVerificationResendCookie,
		Value: strconv.FormatInt(now.Add(-2*time.Minute).Unix(), 10),
	})
	if server.pages().emailVerificationResendTooSoon(expired) {
		t.Fatal("expired cooldown should allow resend")
	}

	active := httptest.NewRequest(http.MethodGet, "/", nil)
	active.AddCookie(&http.Cookie{
		Name:  emailVerificationResendCookie,
		Value: strconv.FormatInt(now.Add(-25*time.Second).Unix(), 10),
	})
	state := server.pages().emailVerificationResendState(active)
	if !state.Disabled || state.RemainingSeconds != 35 || state.AvailableAt != now.Add(35*time.Second).Unix() {
		t.Fatalf("active cooldown state = %+v", state)
	}
}

func TestPostVerificationAppPathForUserIDFallback(t *testing.T) {
	server := &testArea{
		identity: &identitytest.Store{
			GetUserByIDFunc: func(context.Context, string) (identity.User, error) {
				return identity.User{}, errors.New("missing")
			},
		},
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if got := server.pages().postVerificationAppPathForUserID(req, "missing"); got != page.HomePath {
		t.Fatalf("got %q, want %s", got, page.HomePath)
	}

	nilIdentity := &testArea{}
	if got := nilIdentity.pages().postVerificationAppPathForUserID(req, "any"); got != page.HomePath {
		t.Fatalf("nil identity got %q, want %s", got, page.HomePath)
	}
}

func TestMailboxProofSuccessPath(t *testing.T) {
	server := &testArea{
		identity: &identitytest.Store{
			GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
				return identity.User{ID: userID, Email: "user@example.com", EmailVerified: true}, nil
			},
		},
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	if got := server.pages().mailboxProofSuccessPath(req, mailboxProofConfirm, "user-1", false); got != page.WithNotice(page.OnboardingPath, "home_notice_email_verified") {
		t.Fatalf("confirm = %q", got)
	}
	if got := server.pages().mailboxProofSuccessPath(req, mailboxProofInviteAccept, "user-1", false); got != page.HomePath {
		t.Fatalf("invite home = %q", got)
	}
	if got := server.pages().mailboxProofSuccessPath(req, mailboxProofInviteAccept, "user-1", true); got != "/invite/password" {
		t.Fatalf("invite password = %q", got)
	}
	if got := server.pages().mailboxProofSuccessPath(req, mailboxProofPasswordRecovery, "user-1", false); got != page.WithNotice("/login", "login_notice_password_reset_success") {
		t.Fatalf("recovery = %q", got)
	}
}

func TestEmailVerificationWaitingUnauthenticatedRedirects(t *testing.T) {
	server := &testArea{
		identity: &identitytest.Store{},
		site:     pagetest.SiteOf(emailVerificationTemplates()),
		now:      time.Now,
	}
	req := httptest.NewRequest(http.MethodGet, page.VerifyEmailPath, nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if loc := rec.Header().Get("Location"); !strings.Contains(loc, "/login") {
		t.Fatalf("location = %q, want login redirect", loc)
	}
}

func TestEmailVerificationWaitingResendUnauthorizedWithoutSession(t *testing.T) {
	server := &testArea{
		identity: signedInWithoutSecret(identity.User{ID: "user-1", Email: "waiting@example.com"}),
		site:     pagetest.SiteOf(emailVerificationTemplates()),
		now:      time.Now,
	}
	req := httptest.NewRequest(http.MethodPost, page.VerifyEmailPath, strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestEmailVerificationWaitingResendParseFormError(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-resend-parse"
	server := &testArea{
		identity: accesstest.PeopleAsGiven(now, map[string]access.User{
			sessionID: {
				IdentityUserID: "user-1",
				Email:          "waiting@example.com",
				Status:         "active",
				EmailVerified:  false,
			},
		}),
		site: pagetest.SiteOf(emailVerificationTemplates()),
		now:  func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodPost, page.VerifyEmailPath, io.NopCloser(iotest.ErrReader(errors.New("boom body"))))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestRenderEmailVerificationWaitingTemplateError(t *testing.T) {
	server := &testArea{site: pagetest.SiteOf(""), now: time.Now}
	rec := httptest.NewRecorder()
	server.pages().renderEmailVerificationWaiting(rec, httptest.NewRequest(http.MethodGet, "/", nil), &access.User{
		Email: "waiting@example.com",
	}, "", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

// signedInWithoutSecret signs user in with any cookie, and leaves the secret out of the session.
func signedInWithoutSecret(user identity.User) *identitytest.Store {
	return &identitytest.Store{
		RespectEmailVerified: true,
		GetSessionFunc: func(context.Context, string) (identity.Session, error) {
			return identitytest.Session("", user.ID, time.Now().Add(time.Hour)), nil
		},
		GetCurrentUserFunc: func(context.Context, string) (identity.User, error) { return user, nil },
	}
}

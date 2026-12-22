package main

// Email verification HTTP handler tests (waiting path, confirm, gate helpers).

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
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

func TestEmailVerificationUnverifiedMyRedirectsToWaiting(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-unverified"
	identity := testIdentityForSessionsRespectingEmailVerified(now, map[string]AccountUser{
		sessionID: {
			IdentityUserID: "user-1",
			Email:          "unverified@example.com",
			Status:         "active",
			EmailVerified:  false,
		},
	})
	server := &Server{
		identity:    identity,
		store:       taxonomy.NewMemoryStore(),
		site:        pagetest.SiteOf(emailVerificationTemplates()),
		enforceAuth: true,
		now:         func() time.Time { return now },
		authorizer:  fakeAuthorizer{},
	}

	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if loc := rec.Header().Get("Location"); loc != emailVerificationPath() {
		t.Fatalf("location = %q, want %s", loc, emailVerificationPath())
	}
}

func TestEmailVerificationWaitingPathRenders(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-waiting"
	identity := testIdentityForSessionsRespectingEmailVerified(now, map[string]AccountUser{
		sessionID: {
			IdentityUserID: "user-1",
			Email:          "waiting@example.com",
			Status:         "active",
			EmailVerified:  false,
		},
	})
	server := &Server{
		identity:    identity,
		store:       taxonomy.NewMemoryStore(),
		site:        pagetest.SiteOf(emailVerificationTemplates()),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, emailVerificationPath(), nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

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
	identity := testIdentityForSessionsRespectingEmailVerified(now, map[string]AccountUser{
		sessionID: {
			IdentityUserID: "user-1",
			Email:          "waiting@example.com",
			Status:         "active",
			EmailVerified:  false,
		},
	})
	server := &Server{
		identity:    identity,
		store:       taxonomy.NewMemoryStore(),
		site:        pagetest.SiteOf(emailVerificationTemplates()),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, emailVerificationPath(), nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	req.AddCookie(&http.Cookie{
		Name:  emailVerificationResendCookie,
		Value: strconv.FormatInt(now.Add(-30*time.Second).Unix(), 10),
	})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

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
	server := &Server{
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
		store: taxonomy.NewMemoryStore(),
		site:  pagetest.SiteOf(emailVerificationTemplates()),
		now:   func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, emailVerificationConfirmPath()+"?userId=user-1&secret=secret-1", nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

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
	server := &Server{
		identity: &identitytest.Store{
			GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
				return identity.User{ID: userID, Email: "member@example.com", OrgSlug: "acme", EmailVerified: false}, nil
			},
			CompleteEmailVerificationFunc: func(_ context.Context, userID, secret string) error {
				return nil
			},
		},
		store: taxonomy.NewMemoryStore(),
		site:  pagetest.SiteOf(emailVerificationTemplates()),
		now:   func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, emailVerificationConfirmPath()+"?userId=user-1&secret=secret-1", nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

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
	if got := (&Server{site: pagetest.SiteOf("")}).verifyRedirectURL(req); got != "http://attesta.local/verify/confirm" {
		t.Fatalf("verifyRedirectURL = %q", got)
	}
	t.Setenv("PUBLIC_BASE_URL", "https://app.example")
	if got := (&Server{site: pagetest.SiteOf("")}).verifyRedirectURL(req); got != "https://app.example/verify/confirm" {
		t.Fatalf("configured verify redirect = %q", got)
	}
}

func TestEmailVerificationWaitingAlreadyVerifiedRedirects(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name    string
		user    AccountUser
		wantLoc string
	}{
		{
			name: "unaffiliated goes onboarding",
			user: AccountUser{
				IdentityUserID: "user-1",
				Email:          "verified@example.com",
				Status:         "active",
				EmailVerified:  true,
			},
			wantLoc: page.OnboardingPath,
		},
		{
			name: "affiliated goes home",
			user: AccountUser{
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
			server := &Server{
				identity:    testIdentityForSessions(now, map[string]AccountUser{sessionID: tc.user}),
				store:       taxonomy.NewMemoryStore(),
				site:        pagetest.SiteOf(emailVerificationTemplates()),
				enforceAuth: true,
				now:         func() time.Time { return now },
			}
			req := httptest.NewRequest(http.MethodGet, emailVerificationPath(), nil)
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
			rec := httptest.NewRecorder()
			testMux(server).ServeHTTP(rec, req)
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
	identity := testIdentityForSessionsRespectingEmailVerified(now, map[string]AccountUser{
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
	server := &Server{
		identity:    identity,
		store:       taxonomy.NewMemoryStore(),
		site:        pagetest.SiteOf(emailVerificationTemplates()),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, emailVerificationPath(), strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	want := emailVerificationPath() + "?notice=" + url.QueryEscape("verify_notice_sent")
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
	identity := testIdentityForSessionsRespectingEmailVerified(now, map[string]AccountUser{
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
	server := &Server{
		identity:    identity,
		store:       taxonomy.NewMemoryStore(),
		site:        pagetest.SiteOf(emailVerificationTemplates()),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, emailVerificationPath(), strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	req.AddCookie(&http.Cookie{Name: localeCookie, Value: "en"})
	req.AddCookie(&http.Cookie{
		Name:  emailVerificationResendCookie,
		Value: strconv.FormatInt(now.Add(-30*time.Second).Unix(), 10),
	})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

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
	identity := testIdentityForSessionsRespectingEmailVerified(now, map[string]AccountUser{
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
	server := &Server{
		identity:    identity,
		store:       taxonomy.NewMemoryStore(),
		site:        pagetest.SiteOf(emailVerificationTemplates()),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, emailVerificationPath(), strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	req.AddCookie(&http.Cookie{Name: localeCookie, Value: "en"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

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
	server := &Server{
		identity: testIdentityForSessionsRespectingEmailVerified(now, map[string]AccountUser{
			sessionID: {
				IdentityUserID: "user-1",
				Email:          "waiting@example.com",
				Status:         "active",
				EmailVerified:  false,
			},
		}),
		store:       taxonomy.NewMemoryStore(),
		site:        pagetest.SiteOf(emailVerificationTemplates()),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodPut, emailVerificationPath(), nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestEmailVerificationWaitingGETShowsNoticeAndCooldown(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-notice"
	server := &Server{
		site: testSite(t),
		identity: testIdentityForSessionsRespectingEmailVerified(now, map[string]AccountUser{
			sessionID: {
				IdentityUserID: "user-1",
				Email:          "waiting@example.com",
				Status:         "active",
				EmailVerified:  false,
			},
		}),
		store:       taxonomy.NewMemoryStore(),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodGet, emailVerificationPath()+"?notice="+url.QueryEscape("verify_notice_sent"), nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	req.AddCookie(&http.Cookie{Name: localeCookie, Value: "en"})
	req.AddCookie(&http.Cookie{
		Name:  emailVerificationResendCookie,
		Value: strconv.FormatInt(now.Unix(), 10),
	})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	want := loadTestCatalogs(t)["en"].T("verify_notice_sent")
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
		server := &Server{
			identity:    &identitytest.Store{},
			store:       taxonomy.NewMemoryStore(),
			enforceAuth: true,
			now:         func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, emailVerificationConfirmPath(), nil)
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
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
		server := &Server{
			identity: testIdentityForSessionsRespectingEmailVerified(now, map[string]AccountUser{
				sessionID: {
					IdentityUserID: "user-1",
					Email:          "waiting@example.com",
					Status:         "active",
					EmailVerified:  false,
				},
			}),
			store:       taxonomy.NewMemoryStore(),
			enforceAuth: true,
			now:         func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, emailVerificationConfirmPath()+"?userId=user-1", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d", rec.Code)
		}
		want := emailVerificationPath() + "?notice=" + failedNotice
		if loc := rec.Header().Get("Location"); loc != want {
			t.Fatalf("location = %q, want %s", loc, want)
		}
	})

	t.Run("complete error redirects to login", func(t *testing.T) {
		server := &Server{
			identity: &identitytest.Store{
				GetUserByIDFunc: func(context.Context, string) (identity.User, error) {
					return identity.User{ID: "user-1", EmailVerified: false}, nil
				},
				CompleteEmailVerificationFunc: func(context.Context, string, string) error {
					return errors.New("bad secret")
				},
			},
			store:       taxonomy.NewMemoryStore(),
			enforceAuth: true,
			now:         func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, emailVerificationConfirmPath()+"?userId=user-1&secret=bad", nil)
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d", rec.Code)
		}
		want := "/login?notice=" + failedNotice
		if loc := rec.Header().Get("Location"); loc != want {
			t.Fatalf("location = %q, want %s", loc, want)
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		server := &Server{identity: &identitytest.Store{}, store: taxonomy.NewMemoryStore()}
		req := httptest.NewRequest(http.MethodPost, emailVerificationConfirmPath(), nil)
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d", rec.Code)
		}
	})

	t.Run("nil identity not found", func(t *testing.T) {
		server := &Server{store: taxonomy.NewMemoryStore()}
		req := httptest.NewRequest(http.MethodGet, emailVerificationConfirmPath()+"?userId=u&secret=s", nil)
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d", rec.Code)
		}
	})
}

func TestDenyIfUnverifiedPost(t *testing.T) {
	server := &Server{identity: &identitytest.Store{}, enforceAuth: true}
	unverified := AccountUser{Email: "u@example.com", EmailVerified: false}
	rec := httptest.NewRecorder()
	if !server.denyIfUnverifiedPost(rec, unverified) {
		t.Fatal("expected deny for unverified user")
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}

	verified := AccountUser{Email: "v@example.com", EmailVerified: true}
	recOK := httptest.NewRecorder()
	if server.denyIfUnverifiedPost(recOK, verified) {
		t.Fatal("did not expect deny for verified user")
	}
}

func TestRequireVerifiedPostDeniesUnverified(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-post-deny"
	server := &Server{
		identity: testIdentityForSessionsRespectingEmailVerified(now, map[string]AccountUser{
			sessionID: {
				IdentityUserID: "user-1",
				Email:          "waiting@example.com",
				Status:         "active",
				EmailVerified:  false,
			},
		}),
		store:       taxonomy.NewMemoryStore(),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodPost, "/anything", strings.NewReader(""))
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	if _, _, ok := server.requireVerifiedPost(rec, req); ok {
		t.Fatal("expected requireVerifiedPost to deny unverified user")
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestNestedMyAddressesSendUnverifiedToVerify(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-nested-gate"
	unverified := AccountUser{
		IdentityUserID: "user-1",
		Email:          "waiting@example.com",
		Status:         "active",
		EmailVerified:  false,
	}
	server := &Server{
		identity:    testIdentityForSessionsRespectingEmailVerified(now, map[string]AccountUser{sessionID: unverified}),
		store:       taxonomy.NewMemoryStore(),
		site:        pagetest.SiteOf(emailVerificationTemplates()),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	pageReq := httptest.NewRequest(http.MethodGet, "/my/streams/demo/", nil)
	pageReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	pageRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(pageRec, pageReq)
	if pageRec.Code != http.StatusSeeOther {
		t.Fatalf("stream page status = %d, want %d", pageRec.Code, http.StatusSeeOther)
	}
	if loc := pageRec.Header().Get("Location"); loc != emailVerificationPath() {
		t.Fatalf("stream page location = %q, want %s", loc, emailVerificationPath())
	}

	postReq := httptest.NewRequest(http.MethodPost, leaveOrganizationPath(), nil)
	postReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	postRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusSeeOther {
		t.Fatalf("leave org status = %d, want %d", postRec.Code, http.StatusSeeOther)
	}
	if loc := postRec.Header().Get("Location"); loc != emailVerificationPath() {
		t.Fatalf("leave org location = %q, want %s", loc, emailVerificationPath())
	}
}

func TestEmailVerificationResendTooSoonEdges(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	server := &Server{now: func() time.Time { return now }}

	noCookie := httptest.NewRequest(http.MethodGet, "/", nil)
	if server.emailVerificationResendTooSoon(noCookie) {
		t.Fatal("no cookie should not be too soon")
	}

	bad := httptest.NewRequest(http.MethodGet, "/", nil)
	bad.AddCookie(&http.Cookie{Name: emailVerificationResendCookie, Value: "not-a-number"})
	if server.emailVerificationResendTooSoon(bad) {
		t.Fatal("invalid cookie should not be too soon")
	}

	expired := httptest.NewRequest(http.MethodGet, "/", nil)
	expired.AddCookie(&http.Cookie{
		Name:  emailVerificationResendCookie,
		Value: strconv.FormatInt(now.Add(-2*time.Minute).Unix(), 10),
	})
	if server.emailVerificationResendTooSoon(expired) {
		t.Fatal("expired cooldown should allow resend")
	}

	active := httptest.NewRequest(http.MethodGet, "/", nil)
	active.AddCookie(&http.Cookie{
		Name:  emailVerificationResendCookie,
		Value: strconv.FormatInt(now.Add(-25*time.Second).Unix(), 10),
	})
	state := server.emailVerificationResendState(active)
	if !state.Disabled || state.RemainingSeconds != 35 || state.AvailableAt != now.Add(35*time.Second).Unix() {
		t.Fatalf("active cooldown state = %+v", state)
	}
}

func TestVerifiedLandingPath(t *testing.T) {
	server := &Server{store: taxonomy.NewMemoryStore()}

	cases := []struct {
		name string
		user *AccountUser
		next string
		want string
	}{
		{name: "nil user", user: nil, want: emailVerificationPath()},
		{
			name: "unverified goes verify",
			user: &AccountUser{Email: "u@example.com", EmailVerified: false},
			next: page.HomePath,
			want: emailVerificationPath(),
		},
		{
			name: "unaffiliated empty next goes onboarding",
			user: &AccountUser{Email: "u@example.com", EmailVerified: true},
			want: page.OnboardingPath,
		},
		{
			name: "unaffiliated app home goes onboarding",
			user: &AccountUser{Email: "u@example.com", EmailVerified: true},
			next: page.HomePath,
			want: page.OnboardingPath,
		},
		{
			name: "unaffiliated app home slash goes onboarding",
			user: &AccountUser{Email: "u@example.com", EmailVerified: true},
			next: page.HomePath + "/",
			want: page.OnboardingPath,
		},
		{
			name: "unaffiliated explicit next wins",
			user: &AccountUser{Email: "u@example.com", EmailVerified: true},
			next: "/my/streams/workflow/",
			want: "/my/streams/workflow/",
		},
		{
			name: "affiliated empty next goes home",
			user: &AccountUser{Email: "m@example.com", OrgSlug: "acme", EmailVerified: true},
			want: page.HomePath,
		},
		{
			name: "affiliated app home stays home",
			user: &AccountUser{Email: "m@example.com", OrgSlug: "acme", EmailVerified: true},
			next: page.HomePath,
			want: page.HomePath,
		},
		{
			name: "affiliated explicit next wins",
			user: &AccountUser{Email: "m@example.com", OrgSlug: "acme", EmailVerified: true},
			next: "/admin/organizations",
			want: "/admin/organizations",
		},
		{
			name: "unsafe next unaffiliated goes onboarding",
			user: &AccountUser{Email: "u@example.com", EmailVerified: true},
			next: "https://evil.example/",
			want: page.OnboardingPath,
		},
		{
			name: "unsafe next affiliated goes home",
			user: &AccountUser{Email: "m@example.com", OrgSlug: "acme", EmailVerified: true},
			next: "https://evil.example/",
			want: page.HomePath,
		},
		{
			name: "platform admin unverified unaffiliated goes onboarding",
			user: &AccountUser{Email: "admin@example.com", IsPlatformAdmin: true, EmailVerified: false},
			want: page.OnboardingPath,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := server.verifiedLandingPath(tc.user, tc.next); got != tc.want {
				t.Fatalf("verifiedLandingPath = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPostVerificationAppPathForUserIDFallback(t *testing.T) {
	server := &Server{
		identity: &identitytest.Store{
			GetUserByIDFunc: func(context.Context, string) (identity.User, error) {
				return identity.User{}, errors.New("missing")
			},
		},
		store: taxonomy.NewMemoryStore(),
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if got := server.postVerificationAppPathForUserID(req, "missing"); got != page.HomePath {
		t.Fatalf("got %q, want %s", got, page.HomePath)
	}

	nilIdentity := &Server{store: taxonomy.NewMemoryStore()}
	if got := nilIdentity.postVerificationAppPathForUserID(req, "any"); got != page.HomePath {
		t.Fatalf("nil identity got %q, want %s", got, page.HomePath)
	}
}

func TestMailboxProofSuccessPath(t *testing.T) {
	server := &Server{
		identity: &identitytest.Store{
			GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
				return identity.User{ID: userID, Email: "user@example.com", EmailVerified: true}, nil
			},
		},
		store: taxonomy.NewMemoryStore(),
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	if got := server.mailboxProofSuccessPath(req, mailboxProofConfirm, "user-1", false); got != page.WithNotice(page.OnboardingPath, "home_notice_email_verified") {
		t.Fatalf("confirm = %q", got)
	}
	if got := server.mailboxProofSuccessPath(req, mailboxProofInviteAccept, "user-1", false); got != page.HomePath {
		t.Fatalf("invite home = %q", got)
	}
	if got := server.mailboxProofSuccessPath(req, mailboxProofInviteAccept, "user-1", true); got != "/invite/password" {
		t.Fatalf("invite password = %q", got)
	}
	if got := server.mailboxProofSuccessPath(req, mailboxProofPasswordRecovery, "user-1", false); got != page.WithNotice("/login", "login_notice_password_reset_success") {
		t.Fatalf("recovery = %q", got)
	}
}

func TestEmailVerificationWaitingUnauthenticatedRedirects(t *testing.T) {
	server := &Server{
		identity:    &identitytest.Store{},
		store:       taxonomy.NewMemoryStore(),
		site:        pagetest.SiteOf(emailVerificationTemplates()),
		enforceAuth: true,
		now:         time.Now,
	}
	req := httptest.NewRequest(http.MethodGet, emailVerificationPath(), nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if loc := rec.Header().Get("Location"); !strings.Contains(loc, "/login") {
		t.Fatalf("location = %q, want login redirect", loc)
	}
}

func TestEmailVerificationWaitingResendUnauthorizedWithoutSession(t *testing.T) {
	// enforceAuth off returns a nil session from requireAuthenticatedPage.
	server := &Server{
		identity:    &identitytest.Store{},
		store:       taxonomy.NewMemoryStore(),
		site:        pagetest.SiteOf(emailVerificationTemplates()),
		enforceAuth: false,
		now:         time.Now,
	}
	req := httptest.NewRequest(http.MethodPost, emailVerificationPath(), strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestEmailVerificationWaitingResendParseFormError(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-resend-parse"
	server := &Server{
		identity: testIdentityForSessionsRespectingEmailVerified(now, map[string]AccountUser{
			sessionID: {
				IdentityUserID: "user-1",
				Email:          "waiting@example.com",
				Status:         "active",
				EmailVerified:  false,
			},
		}),
		store:       taxonomy.NewMemoryStore(),
		site:        pagetest.SiteOf(emailVerificationTemplates()),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodPost, emailVerificationPath(), errReadCloser{})
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestRenderEmailVerificationWaitingTemplateError(t *testing.T) {
	server := &Server{site: pagetest.SiteOf(""), now: time.Now}
	rec := httptest.NewRecorder()
	server.renderEmailVerificationWaiting(rec, httptest.NewRequest(http.MethodGet, "/", nil), &AccountUser{
		Email: "waiting@example.com",
	}, "", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

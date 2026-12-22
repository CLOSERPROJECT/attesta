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

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

type loginStatusError struct {
	status int
}

func (e loginStatusError) Error() string {
	return "login status error"
}

func (e loginStatusError) GetStatusCode() int {
	return e.status
}

func TestHandleHomeRedirectsToLoginWhenUnauthenticated(t *testing.T) {
	server := &Server{
		store:       taxonomy.NewMemoryStore(),
		site:        pagetest.SiteOf(testTemplates()),
		enforceAuth: true,
	}
	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	location := rec.Header().Get("Location")
	if location != "/login?next=%2Fmy" {
		t.Fatalf("location = %q, want /login?next=%%2Fmy", location)
	}
}

func TestHandleLoginCreatesSessionCookie(t *testing.T) {
	now := time.Date(2026, 2, 26, 15, 0, 0, 0, time.UTC)
	var loginEmail string
	var loginPassword string
	server := &Server{
		identity: &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				loginEmail = email
				loginPassword = password
				return identitytest.Session("session-secret", "user-1", now.Add(24*time.Hour)), nil
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	form := url.Values{}
	form.Set("email", "u1@example.com")
	form.Set("password", "secure-password")
	form.Set("next", "/my/streams/workflow/")
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if rec.Header().Get("Location") != "/my/streams/workflow/" {
		t.Fatalf("location = %q, want /my/streams/workflow/", rec.Header().Get("Location"))
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != "attesta_session" {
		t.Fatalf("expected attesta_session cookie, got %#v", cookies)
	}
	if cookies[0].Value != "session-secret" {
		t.Fatalf("session cookie value = %q, want session-secret", cookies[0].Value)
	}
	if !cookies[0].Expires.Equal(now.Add(24 * time.Hour)) {
		t.Fatalf("session cookie expiry = %s, want %s", cookies[0].Expires, now.Add(24*time.Hour))
	}
	if loginEmail != "u1@example.com" || loginPassword != "secure-password" {
		t.Fatalf("login credentials = %q/%q", loginEmail, loginPassword)
	}
}

func TestHandleLoginRedirectsByAffiliation(t *testing.T) {
	now := time.Date(2026, 2, 26, 15, 0, 0, 0, time.UTC)

	t.Run("unaffiliated next home goes to onboarding", func(t *testing.T) {
		server := &Server{
			identity: &identitytest.Store{
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identitytest.Session("login-session", "user-1", now.Add(24*time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return identity.User{ID: "user-1", Email: "newbie@example.com", Status: "active", EmailVerified: true}, nil
				},
			},
			store: taxonomy.NewMemoryStore(),
			site:  pagetest.SiteOf(testTemplates()),
			now:   func() time.Time { return now },
		}
		form := url.Values{}
		form.Set("email", "newbie@example.com")
		form.Set("password", "secure-password")
		form.Set("next", "/my")
		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
		}
		if loc := rec.Header().Get("Location"); loc != "/my/onboarding" {
			t.Fatalf("location = %q, want /my/onboarding", loc)
		}
	})

	t.Run("unaffiliated explicit next still wins", func(t *testing.T) {
		server := &Server{
			identity: &identitytest.Store{
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identitytest.Session("login-session-next", "user-1", now.Add(24*time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return identity.User{ID: "user-1", Email: "newbie@example.com", Status: "active", EmailVerified: true}, nil
				},
			},
			store: taxonomy.NewMemoryStore(),
			site:  pagetest.SiteOf(testTemplates()),
			now:   func() time.Time { return now },
		}
		form := url.Values{}
		form.Set("email", "newbie@example.com")
		form.Set("password", "secure-password")
		form.Set("next", "/my/streams/workflow/")
		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
		}
		if loc := rec.Header().Get("Location"); loc != "/my/streams/workflow/" {
			t.Fatalf("location = %q, want /my/streams/workflow/", loc)
		}
	})

	t.Run("affiliated next home stays home", func(t *testing.T) {
		server := &Server{
			identity: &identitytest.Store{
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identitytest.Session("login-session-affiliated", "user-2", now.Add(24*time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return identity.User{ID: "user-2", Email: "member@example.com", OrgSlug: "acme", Status: "active", EmailVerified: true}, nil
				},
			},
			store: taxonomy.NewMemoryStore(),
			site:  pagetest.SiteOf(testTemplates()),
			now:   func() time.Time { return now },
		}
		form := url.Values{}
		form.Set("email", "member@example.com")
		form.Set("password", "secure-password")
		form.Set("next", "/my")
		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
		}
		if loc := rec.Header().Get("Location"); loc != "/my" {
			t.Fatalf("location = %q, want /my", loc)
		}
	})

	t.Run("unverified goes to verification waiting", func(t *testing.T) {
		server := &Server{
			identity: &identitytest.Store{
				RespectEmailVerified: true,
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identitytest.Session("login-session-unverified", "user-3", now.Add(24*time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return identity.User{ID: "user-3", Email: "pending@example.com", Status: "active", EmailVerified: false}, nil
				},
			},
			store: taxonomy.NewMemoryStore(),
			site:  pagetest.SiteOf(testTemplates()),
			now:   func() time.Time { return now },
		}
		form := url.Values{}
		form.Set("email", "pending@example.com")
		form.Set("password", "secure-password")
		form.Set("next", "/my/streams/workflow/")
		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
		}
		if loc := rec.Header().Get("Location"); loc != emailVerificationPath() {
			t.Fatalf("location = %q, want %s", loc, emailVerificationPath())
		}
	})
}

func TestHandleLoginCreatesPlatformAdminSessionCookie(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Date(2026, 2, 26, 15, 0, 0, 0, time.UTC)
	server := &Server{
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	form := url.Values{}
	form.Set("email", "admin@example.com")
	form.Set("password", "change-me")
	form.Set("next", "/admin/organizations")
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if rec.Header().Get("Location") != "/admin/organizations" {
		t.Fatalf("location = %q, want /admin/organizations", rec.Header().Get("Location"))
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != "attesta_session" {
		t.Fatalf("expected attesta_session cookie, got %#v", cookies)
	}
	if cookies[0].Value != platformAdminSessionValue() {
		t.Fatalf("session cookie value = %q, want %q", cookies[0].Value, platformAdminSessionValue())
	}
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

func TestPlatformAdminSessionCookieDoesNotAuthenticateAcrossPorts(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Date(2026, 2, 26, 15, 0, 0, 0, time.UTC)
	server := &Server{
		site:        pagetest.SiteOf(testTemplates()),
		now:         func() time.Time { return now },
		enforceAuth: true,
	}

	form := url.Values{}
	form.Set("email", "admin@example.com")
	form.Set("password", "change-me")
	form.Set("next", "/admin/organizations")
	loginReq := httptest.NewRequest(http.MethodPost, "http://localhost:3000/login", strings.NewReader(form.Encode()))
	loginReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	loginRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(loginRec, loginReq)

	cookies := loginRec.Result().Cookies()
	var sessionCookie *http.Cookie
	for _, cookie := range cookies {
		if cookie.Name == "attesta_session_3000" && cookie.Value != "" {
			sessionCookie = cookie
			break
		}
	}
	if sessionCookie == nil {
		t.Fatalf("expected attesta_session_3000 cookie, got %#v", cookies)
	}
	for _, cookie := range cookies {
		if cookie.Name == "attesta_session" && cookie.MaxAge >= 0 && cookie.Value != "" {
			t.Fatalf("legacy unscoped session cookie should be cleared on port-scoped login, got %#v", cookie)
		}
	}

	samePortReq := httptest.NewRequest(http.MethodGet, "http://localhost:3000/admin", nil)
	samePortReq.AddCookie(sessionCookie)
	if _, _, err := server.currentUser(samePortReq); err != nil {
		t.Fatalf("same-port currentUser: %v", err)
	}

	otherPortReq := httptest.NewRequest(http.MethodGet, "http://localhost:15383/admin", nil)
	otherPortReq.AddCookie(sessionCookie)
	if _, _, err := server.currentUser(otherPortReq); err == nil {
		t.Fatal("expected platform admin cookie from :3000 to be ignored on :15383")
	}

	// Browser-shared legacy name must not authenticate once ports are in use.
	legacyReq := httptest.NewRequest(http.MethodGet, "http://localhost:15383/admin", nil)
	legacyReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	if _, _, err := server.currentUser(legacyReq); err == nil {
		t.Fatal("expected legacy attesta_session cookie to be ignored on a port-scoped host")
	}
}

func TestHandleLoginPlatformAdminRejectsInvalidPassword(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	server := &Server{site: pagetest.SiteOf(testTemplates()), now: time.Now}
	form := url.Values{}
	form.Set("email", "admin@example.com")
	form.Set("password", "wrong-password")
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestHandleLogoutClearsSession(t *testing.T) {
	var deletedSecret string
	server := &Server{
		identity: &identitytest.Store{
			DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error {
				deletedSecret = sessionSecret
				return nil
			},
		},
		now: time.Now,
	}
	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if rec.Header().Get("Location") != "/login" {
		t.Fatalf("location = %q, want /login", rec.Header().Get("Location"))
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != "attesta_session" || cookies[0].Value != "" {
		t.Fatalf("expected cleared attesta_session cookie, got %#v", cookies)
	}
	if deletedSecret != "session-1" {
		t.Fatalf("deleted secret = %q, want session-1", deletedSecret)
	}
}

func TestHandleLogoutSkipsIdentityDeleteForPlatformAdminSession(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	var deleteCalls int
	server := &Server{
		identity: &identitytest.Store{
			DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error {
				deleteCalls++
				return nil
			},
		},
		now: time.Now,
	}
	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if deleteCalls != 0 {
		t.Fatalf("delete calls = %d, want 0", deleteCalls)
	}
}

func TestHandleLoginPageHidesAdminTopbarLinks(t *testing.T) {
	server := &Server{
		store: taxonomy.NewMemoryStore(),
		site:  testSite(t),
	}

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if strings.Contains(body, `href="/admin"`) || strings.Contains(body, `href="/admin/organizations"`) || strings.Contains(body, `href="/my/organization/profile"`) {
		t.Fatalf("expected login page without admin nav links, got %q", body)
	}
	if strings.Contains(body, `class="btn btn-ghost btn-lg nav-action"`) {
		t.Fatalf("expected login page without Login topbar link, got %q", body)
	}
}

func TestHandleHomeShowsAdminTopbarLinkForPlatformAdmin(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	server := &Server{
		store:       taxonomy.NewMemoryStore(),
		site:        testSite(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
	}

	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	adminLabel := loadTestCatalogs(t)[defaultLocale].T("chrome_admin")
	if !strings.Contains(body, `href="/admin"`) || !strings.Contains(body, adminLabel) {
		t.Fatalf("expected Admin link to /admin, got:\n%s", body)
	}
	if strings.Contains(body, `href="/admin/orgs"`) || strings.Contains(body, ">Orgs<") {
		t.Fatalf("legacy Orgs link still present")
	}
}

func TestHandleLoginPageShowsSignupWhenEnabled(t *testing.T) {
	t.Setenv("ANYONE_CAN_CREATE_ACCOUNT", "true")
	server := &Server{identity: &identitytest.Store{}, site: testSite(t)}

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), `href="/signup"`) {
		t.Fatalf("expected signup link, got %q", rec.Body.String())
	}
}

func TestHandleLoginPageShowsNoticeConfirmation(t *testing.T) {
	server := &Server{site: testSite(t)}

	req := httptest.NewRequest(http.MethodGet, "/login?notice=login_notice_password_reset_success", nil)
	req.AddCookie(&http.Cookie{Name: localeCookie, Value: "en"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "Password reset successfully. Now you can enter with your new credentials.") {
		t.Fatalf("expected notice confirmation, got %q", rec.Body.String())
	}
}

func TestHandleLoginRedirectsAuthenticatedUserToHome(t *testing.T) {
	now := time.Date(2026, 2, 26, 15, 0, 0, 0, time.UTC)
	server := &Server{
		identity: &identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				if sessionSecret != "session-auth-login" {
					return identity.Session{}, identity.ErrUnauthorized
				}
				return identitytest.Session(sessionSecret, "user-1", now.Add(24*time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "user-1", Email: "u-auth-login@example.com", Status: "active", EmailVerified: true}, nil
			},
		},
		site:        pagetest.SiteOf(testTemplates()),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-auth-login"})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if rec.Header().Get("Location") != "/my" {
		t.Fatalf("location = %q, want /my", rec.Header().Get("Location"))
	}
}

func TestHandleLoginRejectsInvalidCredentials(t *testing.T) {
	server := &Server{
		site: testSite(t),
		identity: &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				return identity.Session{}, identity.ErrUnauthorized
			},
		},
		now: time.Now,
	}
	form := url.Values{}
	form.Set("email", "u1@example.com")
	form.Set("password", "bad-password")
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: localeCookie, Value: "en"})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if !strings.Contains(rec.Body.String(), "Invalid email or password.") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestHandleLoginBadRequestIdentityErrorRendersFormError(t *testing.T) {
	server := &Server{
		site: testSite(t),
		identity: &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				return identity.Session{}, loginStatusError{status: http.StatusBadRequest}
			},
		},
		now: time.Now,
	}
	form := url.Values{}
	form.Set("email", "u1@example.com")
	form.Set("password", "short")
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: localeCookie, Value: "en"})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if !strings.Contains(rec.Body.String(), `<p class="error">Invalid email or password.</p>`) {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestHandleLoginIdentityUnavailable(t *testing.T) {
	server := &Server{site: pagetest.SiteOf(testTemplates()), now: time.Now}
	form := url.Values{}
	form.Set("email", "u1@example.com")
	form.Set("password", "secure-password")
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestHandleLogoutWithoutCookieStillRedirects(t *testing.T) {
	server := &Server{identity: &identitytest.Store{}, now: time.Now}
	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
}

func TestHandleLogoutBranches(t *testing.T) {
	t.Run("method not allowed", func(t *testing.T) {
		server := &Server{identity: &identitytest.Store{}, now: time.Now}
		req := httptest.NewRequest(http.MethodGet, "/logout", nil)
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})

	t.Run("secure cookie follows forwarded proto", func(t *testing.T) {
		server := &Server{identity: &identitytest.Store{}, now: time.Now}
		req := httptest.NewRequest(http.MethodPost, "/logout", nil)
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		cookies := rec.Result().Cookies()
		if len(cookies) == 0 {
			t.Fatal("expected logout cookie")
		}
		if !cookies[0].Secure {
			t.Fatalf("cookie secure = %v, want true", cookies[0].Secure)
		}
	})
}

func TestHandleLoginFailureReturnsServerError(t *testing.T) {
	server := &Server{
		identity: &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				return identity.Session{}, errors.New("boom")
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  time.Now,
	}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("email=u1%40example.com&password=secret"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestHandleLoginMethodNotAllowed(t *testing.T) {
	server := &Server{site: pagetest.SiteOf(testTemplates()), now: time.Now}
	req := httptest.NewRequest(http.MethodPut, "/login", nil)
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestHandleLoginWriteSessionCookieFailure(t *testing.T) {
	server := &Server{
		identity: &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				return identity.Session{UserID: "user-1", ExpiresAt: time.Now().Add(time.Hour)}, nil
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  time.Now,
	}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("email=u1%40example.com&password=secret"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestHandleSignupDisabledReturnsNotFound(t *testing.T) {
	t.Setenv("ANYONE_CAN_CREATE_ACCOUNT", "false")
	server := &Server{site: pagetest.SiteOf(testTemplates()), now: time.Now}
	req := httptest.NewRequest(http.MethodGet, "/signup", nil)
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestHandleSignupPageRendersWhenEnabled(t *testing.T) {
	t.Setenv("ANYONE_CAN_CREATE_ACCOUNT", "true")
	server := &Server{site: pagetest.SiteOf(testTemplates()), now: time.Now}
	req := httptest.NewRequest(http.MethodGet, "/signup", nil)
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "SIGNUP") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestHandleSignupRedirectsAuthenticatedUser(t *testing.T) {
	t.Setenv("ANYONE_CAN_CREATE_ACCOUNT", "true")
	now := time.Date(2026, 2, 26, 15, 0, 0, 0, time.UTC)
	server := &Server{
		identity: &identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "user-1", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "user-1", Email: "u1@example.com", Status: "active", EmailVerified: true}, nil
			},
		},
		site:        pagetest.SiteOf(testTemplates()),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodGet, "/signup", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-auth-signup"})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if rec.Header().Get("Location") != "/my" {
		t.Fatalf("location = %q, want /my", rec.Header().Get("Location"))
	}
}

func TestHandleSignupRejectsMissingName(t *testing.T) {
	t.Setenv("ANYONE_CAN_CREATE_ACCOUNT", "true")
	server := &Server{identity: &identitytest.Store{}, site: pagetest.SiteOf(testTemplates()), now: time.Now}
	req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader("email=u1%40example.com&password=secure-password"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if !strings.Contains(rec.Body.String(), "signup_error_name_required") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestHandleSignupRejectsWeakPassword(t *testing.T) {
	t.Setenv("ANYONE_CAN_CREATE_ACCOUNT", "true")
	server := &Server{identity: &identitytest.Store{}, site: pagetest.SiteOf(testTemplates()), now: time.Now}
	req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader("name=User+One&email=u1%40example.com&password=short&confirm_password=short"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if !strings.Contains(rec.Body.String(), "auth_error_password_min_length") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestHandleSignupRejectsPasswordMismatch(t *testing.T) {
	t.Setenv("ANYONE_CAN_CREATE_ACCOUNT", "true")
	server := &Server{identity: &identitytest.Store{}, site: pagetest.SiteOf(testTemplates()), now: time.Now}
	req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader("name=User+One&email=u1%40example.com&password=secure-password&confirm_password=other-password"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if !strings.Contains(rec.Body.String(), "signup_error_password_mismatch") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestHandleSignupRejectsEmptyConfirmPassword(t *testing.T) {
	t.Setenv("ANYONE_CAN_CREATE_ACCOUNT", "true")
	server := &Server{identity: &identitytest.Store{}, site: pagetest.SiteOf(testTemplates()), now: time.Now}
	req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader("name=User+One&email=u1%40example.com&password=secure-password"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if !strings.Contains(rec.Body.String(), "signup_error_password_mismatch") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestHandleSignupIdentityUnavailable(t *testing.T) {
	t.Setenv("ANYONE_CAN_CREATE_ACCOUNT", "true")
	server := &Server{site: pagetest.SiteOf(testTemplates()), now: time.Now}
	req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader("name=User+One&email=u1%40example.com&password=secure-password&confirm_password=secure-password"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestHandleSignupCreatesSessionAndRedirectsByOrgMembership(t *testing.T) {
	t.Setenv("ANYONE_CAN_CREATE_ACCOUNT", "true")
	now := time.Date(2026, 2, 26, 15, 0, 0, 0, time.UTC)

	t.Run("without organization redirects to onboarding", func(t *testing.T) {
		var createdEmail string
		var createdPassword string
		var createdName string
		var sessionEmail string
		var sessionPassword string
		server := &Server{
			identity: &identitytest.Store{
				CreateAccountFunc: func(ctx context.Context, email, password, name string) (identity.User, error) {
					createdEmail = email
					createdPassword = password
					createdName = name
					return identity.User{ID: "user-1", Email: email, Status: "active"}, nil
				},
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					sessionEmail = email
					sessionPassword = password
					return identitytest.Session("signup-session", "user-1", now.Add(24*time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return identity.User{ID: "user-1", Email: "new@example.com", Status: "active"}, nil
				},
			},
			store: taxonomy.NewMemoryStore(),
			site:  pagetest.SiteOf(testTemplates()),
			now:   func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader("name=New+User&email=New%40Example.com&password=secure-password&confirm_password=secure-password"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
		}
		if rec.Header().Get("Location") != "/verify" {
			t.Fatalf("location = %q, want /verify", rec.Header().Get("Location"))
		}
		if createdEmail != "new@example.com" || createdPassword != "secure-password" || createdName != "New User" {
			t.Fatalf("create account args = %q/%q/%q", createdEmail, createdPassword, createdName)
		}
		if sessionEmail != "new@example.com" || sessionPassword != "secure-password" {
			t.Fatalf("create session args = %q/%q", sessionEmail, sessionPassword)
		}
		cookies := rec.Result().Cookies()
		if len(cookies) == 0 || cookies[0].Name != "attesta_session" || cookies[0].Value != "signup-session" {
			t.Fatalf("session cookies = %#v", cookies)
		}
	})

	t.Run("existing org membership redirects to verification waiting", func(t *testing.T) {
		server := &Server{
			identity: &identitytest.Store{
				CreateAccountFunc: func(ctx context.Context, email, password, name string) (identity.User, error) {
					return identity.User{}, identity.ErrUnauthorized
				},
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identitytest.Session("signup-session-org", "user-2", now.Add(24*time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return identity.User{ID: "user-2", Email: "member@example.com", OrgSlug: "acme", Status: "active"}, nil
				},
			},
			store: taxonomy.NewMemoryStore(),
			site:  pagetest.SiteOf(testTemplates()),
			now:   func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader("name=Member&email=member%40example.com&password=secure-password&confirm_password=secure-password"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
		}
		if rec.Header().Get("Location") != "/verify" {
			t.Fatalf("location = %q, want /verify", rec.Header().Get("Location"))
		}
	})
}

func TestHandleSignupReturnsServerErrors(t *testing.T) {
	t.Setenv("ANYONE_CAN_CREATE_ACCOUNT", "true")
	now := time.Date(2026, 2, 26, 15, 0, 0, 0, time.UTC)

	t.Run("create account failure", func(t *testing.T) {
		server := &Server{
			identity: &identitytest.Store{
				CreateAccountFunc: func(ctx context.Context, email, password, name string) (identity.User, error) {
					return identity.User{}, errors.New("boom")
				},
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader("name=User+One&email=u1%40example.com&password=secure-password&confirm_password=secure-password"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
	})

	t.Run("load current user failure", func(t *testing.T) {
		server := &Server{
			identity: &identitytest.Store{
				CreateAccountFunc: func(ctx context.Context, email, password, name string) (identity.User, error) {
					return identity.User{ID: "user-1", Email: email, Status: "active"}, nil
				},
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identitytest.Session("signup-session", "user-1", now.Add(24*time.Hour)), nil
				},
				GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
					return identity.User{}, errors.New("boom")
				},
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader("name=User+One&email=u1%40example.com&password=secure-password&confirm_password=secure-password"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
	})
}

func TestHandleSignupAdditionalBranches(t *testing.T) {
	t.Setenv("ANYONE_CAN_CREATE_ACCOUNT", "true")
	now := time.Date(2026, 2, 26, 15, 0, 0, 0, time.UTC)

	t.Run("method not allowed", func(t *testing.T) {
		server := &Server{site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPut, "/signup", nil)
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})

	t.Run("invalid form", func(t *testing.T) {
		server := &Server{identity: &identitytest.Store{}, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader("%zz"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})

	t.Run("create session failure", func(t *testing.T) {
		server := &Server{
			identity: &identitytest.Store{
				CreateAccountFunc: func(ctx context.Context, email, password, name string) (identity.User, error) {
					return identity.User{ID: "user-1", Email: email, Status: "active"}, nil
				},
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identity.Session{}, errors.New("boom")
				},
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader("name=User+One&email=u1%40example.com&password=this-is-strong-enough&confirm_password=this-is-strong-enough"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
	})

	t.Run("write session cookie failure", func(t *testing.T) {
		server := &Server{
			identity: &identitytest.Store{
				CreateAccountFunc: func(ctx context.Context, email, password, name string) (identity.User, error) {
					return identity.User{ID: "user-1", Email: email, Status: "active"}, nil
				},
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identity.Session{UserID: "user-1", ExpiresAt: now.Add(24 * time.Hour)}, nil
				},
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader("name=User+One&email=u1%40example.com&password=this-is-strong-enough&confirm_password=this-is-strong-enough"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
	})
}

package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestRequestedRoleSlugs(t *testing.T) {
	form := url.Values{}
	form["roles"] = []string{" qa-reviewer ", "org-admin"}
	got := requestedRoleSlugs(form)
	if len(got) != 2 || got[0] != "qa-reviewer" || got[1] != "org-admin" {
		t.Fatalf("requestedRoleSlugs = %#v", got)
	}

	legacy := url.Values{}
	legacy.Set("role", " dep2 ")
	got = requestedRoleSlugs(legacy)
	if len(got) != 1 || got[0] != "dep2" {
		t.Fatalf("requestedRoleSlugs legacy role = %#v, want [dep2]", got)
	}
}

func TestAccountUserFromIdentity(t *testing.T) {
	user := accountUserFromIdentity(identity.User{
		ID:            "user-1",
		Email:         "legacy@example.com",
		OrgSlug:       "acme",
		RoleSlugs:     []string{"qa-reviewer"},
		IsOrgAdmin:    false,
		Status:        "pending",
		EmailVerified: true,
	})
	if user.IdentityUserID != "user-1" || user.Email != "legacy@example.com" || user.OrgSlug != "acme" || len(user.RoleSlugs) != 1 || user.RoleSlugs[0] != "qa-reviewer" || user.Status != "pending" {
		t.Fatalf("user = %#v", user)
	}
	if !user.EmailVerified {
		t.Fatalf("EmailVerified = %#v, want true", user.EmailVerified)
	}
	if !user.ID.IsZero() {
		t.Fatalf("user ID = %s, want zero value for Appwrite-backed account", user.ID.Hex())
	}

	unverified := accountUserFromIdentity(identity.User{
		ID:            "user-2",
		Email:         "new@example.com",
		EmailVerified: false,
	})
	if unverified.EmailVerified {
		t.Fatalf("EmailVerified = %#v, want false", unverified.EmailVerified)
	}
}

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

func TestRequestURLsAndCookieHelpers(t *testing.T) {
	t.Setenv("PUBLIC_BASE_URL", "")
	req := httptest.NewRequest(http.MethodGet, "http://attesta.local/", nil)
	if got := page.RequestOrigin(req); got != "http://attesta.local" {
		t.Fatalf("requestBaseURL = %q", got)
	}
	if got := (&Server{site: pagetest.SiteOf("")}).resetRedirectURL(req); got != "http://attesta.local/reset/confirm" {
		t.Fatalf("resetRedirectURL = %q", got)
	}
	if got := (&Server{site: pagetest.SiteOf("")}).verifyRedirectURL(req); got != "http://attesta.local/verify/confirm" {
		t.Fatalf("verifyRedirectURL = %q", got)
	}
	if got := pagetest.SiteOf("").InviteURL(req); got != "http://attesta.local/invite/accept" {
		t.Fatalf("inviteRedirectURL = %q", got)
	}

	t.Setenv("PUBLIC_BASE_URL", "https://app.example")
	if got := (&Server{site: pagetest.SiteOf("")}).resetRedirectURL(req); got != "https://app.example/reset/confirm" {
		t.Fatalf("configured reset redirect = %q", got)
	}
	if got := (&Server{site: pagetest.SiteOf("")}).verifyRedirectURL(req); got != "https://app.example/verify/confirm" {
		t.Fatalf("configured verify redirect = %q", got)
	}
	if got := pagetest.SiteOf("").InviteURL(req); got != "https://app.example/invite/accept" {
		t.Fatalf("configured invite redirect = %q", got)
	}

	secureReq := httptest.NewRequest(http.MethodGet, "http://attesta.local/", nil)
	secureReq.Header.Set("X-Forwarded-Proto", "https")
	if got := page.RequestOrigin(secureReq); got != "https://attesta.local" {
		t.Fatalf("secure requestBaseURL = %q", got)
	}

	hostlessReq := httptest.NewRequest(http.MethodGet, "/", nil)
	hostlessReq.Host = ""
	if got := page.RequestOrigin(hostlessReq); got != "http://localhost:3000" {
		t.Fatalf("hostless requestBaseURL = %q", got)
	}
	noticeReq := httptest.NewRequest(http.MethodGet, "http://attesta.local/my?notice=home_notice_email_verified", nil)
	if got := requestNotice(noticeReq); got != "home_notice_email_verified" {
		t.Fatalf("requestNotice = %q", got)
	}
	if got := requestNotice(nil); got != "" {
		t.Fatalf("nil request notice = %q", got)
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

func TestStableOrgHelpers(t *testing.T) {
	orgID := stableOrgObjectID("Acme")
	if orgID == primitive.NilObjectID {
		t.Fatal("stable org object id should not be nil")
	}
}

func TestOrgAdminGuard(t *testing.T) {
	now := time.Now().UTC()
	people := map[string]AccountUser{
		"admin":  {OrgSlug: "acme", Email: "admin@example.com", RoleSlugs: []string{"org-admin"}},
		"member": {OrgSlug: "acme", Email: "member@example.com", RoleSlugs: []string{"qa-reviewer"}},
		"orphan": {Email: "orphan@example.com", RoleSlugs: []string{"org-admin"}},
	}
	cerbosDown := fakeAuthorizer{accessDecide: func(*AccountUser, string, string, map[string]interface{}, string) (bool, error) {
		return true, errors.New("down")
	}}
	for name, tc := range map[string]struct {
		session    string
		authorizer Authorizer
		status     int
		location   string
	}{
		"signed out":                    {"", fakeAuthorizer{}, http.StatusSeeOther, "/login?next=%2Fmy%2Forganization%2Fusers"},
		"member":                        {"member", fakeAuthorizer{}, http.StatusForbidden, ""},
		"admin":                         {"admin", fakeAuthorizer{}, http.StatusSeeOther, "/my/organization/profile"},
		"admin of no Organization":      {"orphan", fakeAuthorizer{}, http.StatusSeeOther, "/my/onboarding"},
		"admin, Cerbos does not answer": {"admin", cerbosDown, http.StatusBadGateway, ""},
	} {
		t.Run(name, func(t *testing.T) {
			server := &Server{
				authorizer: tc.authorizer, identity: testIdentityForSessions(now, people),
				now: func() time.Time { return now },
			}
			req := httptest.NewRequest(http.MethodGet, "/my/organization/users", nil)
			if tc.session != "" {
				req.AddCookie(&http.Cookie{Name: "attesta_session", Value: tc.session})
			}
			rec := httptest.NewRecorder()
			testMux(server).ServeHTTP(rec, req)
			if rec.Code != tc.status || rec.Header().Get("Location") != tc.location {
				t.Fatalf("response = %d %q, want %d %q", rec.Code, rec.Header().Get("Location"), tc.status, tc.location)
			}
		})
	}
}

func TestPlatformAdminGuard(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	member := AccountUser{ID: primitive.NewObjectID(), Email: "member@example.com", Status: "active"}
	server := &Server{
		authorizer: fakeAuthorizer{},
		identity:   testIdentityForSessions(now, map[string]AccountUser{"session-member": member}),
		now:        func() time.Time { return now },
	}

	t.Run("unauthenticated redirects", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login?next=%2Fadmin" {
			t.Fatalf("response = %d %q", rec.Code, rec.Header().Get("Location"))
		}
	})

	t.Run("platform admin allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/organizations" {
			t.Fatalf("response = %d %q", rec.Code, rec.Header().Get("Location"))
		}
	})

	t.Run("non platform admin forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-member"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
		}
	})

	t.Run("nobody while Cerbos does not answer", func(t *testing.T) {
		down := *server
		down.authorizer = fakeAuthorizer{accessDecide: func(*AccountUser, string, string, map[string]interface{}, string) (bool, error) {
			return true, errors.New("down")
		}}
		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
		rec := httptest.NewRecorder()
		testMux(&down).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadGateway)
		}
	})
}

func TestSessionTTLDaysAndNewSessionID(t *testing.T) {
	t.Setenv("SESSION_TTL_DAYS", "45")
	if got := sessionTTLDays(); got != 45 {
		t.Fatalf("sessionTTLDays = %d, want 45", got)
	}

	t.Setenv("SESSION_TTL_DAYS", "0")
	if got := sessionTTLDays(); got != 30 {
		t.Fatalf("sessionTTLDays zero = %d, want 30", got)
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

func TestIsDuplicateSlugError(t *testing.T) {
	if isDuplicateSlugError(nil) {
		t.Fatal("nil error should not be duplicate slug")
	}
	if !isDuplicateSlugError(errors.New("slug already exists")) {
		t.Fatal("expected slug already exists to match")
	}
	if !isDuplicateSlugError(errors.New("duplicate key")) {
		t.Fatal("expected duplicate key to match")
	}
	if isDuplicateSlugError(errors.New("boom")) {
		t.Fatal("unexpected duplicate slug match")
	}
}

package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

func TestAPICaller(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	guards := access.New(testIdentityForSessionsRespectingEmailVerified(now, map[string]access.User{
		"waiting":  {Email: "waiting@example.com"},
		"verified": {Email: "verified@example.com", EmailVerified: true},
	}), nil, nil, func() time.Time { return now })
	for _, tc := range []struct {
		session, email string
		status         int
		body           string
	}{
		{"", "", http.StatusUnauthorized, "unauthorized\n"},
		{"nobody", "", http.StatusUnauthorized, "unauthorized\n"},
		{"waiting", "", http.StatusForbidden, "email verification required\n"},
		{"verified", "verified@example.com", http.StatusOK, ""},
		{access.PlatformAdminSessionValue(), "admin@example.com", http.StatusOK, ""},
	} {
		req := httptest.NewRequest(http.MethodPost, "/anything", nil)
		if tc.session != "" {
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: tc.session})
		}
		rec := httptest.NewRecorder()
		caller, ok := guards.APICaller(rec, req)
		if ok != (tc.email != "") || rec.Code != tc.status || rec.Body.String() != tc.body {
			t.Errorf("%q: %v %d %q, want %d %q", tc.session, ok, rec.Code, rec.Body.String(), tc.status, tc.body)
		}
		if ok && caller.User.Email != tc.email {
			t.Errorf("%q is %q, want %q", tc.session, caller.User.Email, tc.email)
		}
	}
}

func TestOrgAdminGuard(t *testing.T) {
	now := time.Now().UTC()
	people := map[string]access.User{
		"admin":  {OrgSlug: "acme", Email: "admin@example.com", RoleSlugs: []string{"org-admin"}},
		"member": {OrgSlug: "acme", Email: "member@example.com", RoleSlugs: []string{"qa-reviewer"}},
		"orphan": {Email: "orphan@example.com", RoleSlugs: []string{"org-admin"}},
	}
	cerbosDown := fakeAuthorizer{accessDecide: func(*access.User, string, string, map[string]interface{}, string) (bool, error) {
		return true, errors.New("down")
	}}
	for name, tc := range map[string]struct {
		session    string
		authorizer access.Authorizer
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
	member := access.User{Email: "member@example.com", Status: "active"}
	server := &Server{
		authorizer: fakeAuthorizer{},
		identity:   testIdentityForSessions(now, map[string]access.User{"session-member": member}),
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
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: access.PlatformAdminSessionValue()})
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
		down.authorizer = fakeAuthorizer{accessDecide: func(*access.User, string, string, map[string]interface{}, string) (bool, error) {
			return true, errors.New("down")
		}}
		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: access.PlatformAdminSessionValue()})
		rec := httptest.NewRecorder()
		testMux(&down).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadGateway)
		}
	})
}

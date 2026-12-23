package accesstest_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/router"
)

// TestAnArea is how the tests of an area use this package: its rows, behind the real guards.
func TestAnArea(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	users := map[string]access.User{
		"member": {Email: "m@acme.test", OrgSlug: "acme", RoleSlugs: []string{"operator"}},
		"admin":  {Email: "a@acme.test", OrgSlug: "acme", RoleSlugs: []string{"org-admin"}},
	}
	area := func(is access.Guards) http.Handler {
		return router.New(
			is.OrgAdmin("GET /organization", func(w http.ResponseWriter, _ *http.Request, v access.OrgAdmin) {
				_, _ = io.WriteString(w, v.User.OrgSlug)
			}),
			is.PlatformAdmin("GET /admin", func(w http.ResponseWriter, _ *http.Request, v access.PlatformAdmin) {
				_, _ = io.WriteString(w, v.User.Email)
			}),
		)
	}
	clock := func() time.Time { return now }
	served := area(access.New(accesstest.People(now, users), nil, accesstest.Cerbos{}, clock))
	unconfirmed := area(access.New(accesstest.PeopleAsGiven(now, users), nil, accesstest.Cerbos{}, clock))

	for _, tc := range []struct {
		area             http.Handler
		session, address string
		status           int
		body             string
	}{
		{served, "admin", "/organization", http.StatusOK, "acme"},
		{served, "member", "/organization", http.StatusForbidden, "forbidden\n"},
		{served, "admin", "/admin", http.StatusForbidden, "forbidden\n"},
		{served, accesstest.PlatformAdminSession(), "/admin", http.StatusOK, accesstest.PlatformAdmin().Email},
		{served, accesstest.PlatformAdminSession(), "/organization", http.StatusForbidden, "forbidden\n"},
		{served, "stranger", "/organization", http.StatusSeeOther, ""},
		{unconfirmed, "admin", "/organization", http.StatusSeeOther, ""},
	} {
		r := httptest.NewRequest(http.MethodGet, tc.address, nil)
		r.AddCookie(&http.Cookie{Name: "attesta_session", Value: tc.session})
		w := httptest.NewRecorder()
		tc.area.ServeHTTP(w, r)
		if w.Code != tc.status || tc.body != "" && w.Body.String() != tc.body {
			t.Errorf("%s %s: %d %q, want %d %q", tc.session, tc.address, w.Code, w.Body.String(), tc.status, tc.body)
		}
	}
}

func TestCerbosOpensNothingElse(t *testing.T) {
	admin := &access.User{IsPlatformAdmin: true, RoleSlugs: []string{"org-admin"}}
	for _, tc := range []struct {
		user         *access.User
		kind, action string
	}{
		{nil, "org_admin_console", "access"},
		{admin, "org_admin_console", "delete"},
		{admin, "cellar", "access"},
	} {
		if allowed, err := (accesstest.Cerbos{}).CanAccess(t.Context(), tc.user, tc.kind, "id", nil, tc.action); allowed || err != nil {
			t.Errorf("%+v: %v %v", tc, allowed, err)
		}
	}
	yes := accesstest.Cerbos{Decide: func(*access.User, string, string, map[string]interface{}, string) (bool, error) { return true, nil }}
	if allowed, err := yes.CanAccess(t.Context(), nil, "cellar", "id", nil, "delete"); !allowed || err != nil {
		t.Errorf("Decide was not asked: %v %v", allowed, err)
	}
}

func TestPlatformAdminNeedsTheSettings(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "")
	t.Setenv("ADMIN_PASSWORD", "")
	defer func() {
		if recover() == nil {
			t.Error("a Platform Admin without ADMIN_EMAIL")
		}
	}()
	accesstest.PlatformAdminSession()
}

package access_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/router"
)

var (
	now   = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	clock = func() time.Time { return now }
)

// visitors are in the order of the columns below. Each has the session of their name.
var visitors = []string{"signed out", "not verified", "no Org", "waiting", "member", "Org admin", "admin of none", "Platform Admin"}

var users = map[string]access.User{
	"not verified":  {Email: "unverified@acme.test", OrgSlug: "acme", RoleSlugs: []string{"org-admin"}},
	"no Org":        {Email: "new@x.test", EmailVerified: true},
	"waiting":       {Email: "waiting@x.test", EmailVerified: true},
	"member":        {Email: "member@acme.test", EmailVerified: true, OrgSlug: "acme", RoleSlugs: []string{"operator"}},
	"Org admin":     {Email: "admin@acme.test", EmailVerified: true, OrgSlug: "acme", RoleSlugs: []string{"org-admin"}},
	"admin of none": {Email: "orphan@x.test", EmailVerified: true, RoleSlugs: []string{"org-admin"}},
}

func email(visitor string) string {
	if visitor == "Platform Admin" {
		return "admin@example.com"
	}
	return users[visitor].Email
}

// guardsWith answers for all visitors. The one who is waiting has asked to join acme.
func guardsWith(t *testing.T, authorizer access.Authorizer) access.Guards {
	t.Helper()
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	requests := affiliation.NewMemoryStore()
	if _, err := requests.InsertJoinRequest(t.Context(), affiliation.JoinRequest{
		RequesterUserID: "waiting@x.test", RequesterEmail: "waiting@x.test", OrgSlug: "acme", CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	people := accesstest.PeopleAsGiven(now, users)
	return access.New(people, affiliation.New(people, requests, nil, clock, nil), authorizer, clock)
}

func ask(row router.Route, visitor string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/here?a=b%20c", nil)
	switch visitor {
	case "signed out":
	case "Platform Admin":
		r.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	default:
		r.AddCookie(&http.Cookie{Name: "attesta_session", Value: visitor})
	}
	w := httptest.NewRecorder()
	router.New(row).ServeHTTP(w, r)
	return w
}

// outcome is "in" when the handler was given this visitor, and otherwise where they are
// sent or the status that refuses them.
func outcome(w *httptest.ResponseRecorder, visitor string) string {
	switch {
	case w.Header().Get("Location") == "/login?next=%2Fhere%3Fa%3Db%2520c":
		return "login"
	case w.Code == http.StatusSeeOther:
		return w.Header().Get("Location")
	case w.Code == http.StatusOK && w.Body.String() == "hello "+email(visitor):
		return "in"
	default:
		return fmt.Sprint(w.Code)
	}
}

func hello(w http.ResponseWriter, v access.Visitor) {
	_, _ = io.WriteString(w, "hello "+v.User.Email)
}

const here = "GET /here"

func signedIn(g access.Guards) router.Route {
	return g.SignedIn(here, func(w http.ResponseWriter, _ *http.Request, v access.SignedIn) { hello(w, v.Visitor) })
}

func unverified(g access.Guards) router.Route {
	return g.Unverified(here, func(w http.ResponseWriter, _ *http.Request, v access.SignedIn) { hello(w, v.Visitor) })
}

func verified(g access.Guards) router.Route {
	return g.Verified(here, func(w http.ResponseWriter, _ *http.Request, v access.Verified) { hello(w, v.Visitor) })
}

func unaffiliated(g access.Guards) router.Route {
	return g.Unaffiliated(here, func(w http.ResponseWriter, _ *http.Request, v access.Verified) { hello(w, v.Visitor) })
}

func freeToAsk(g access.Guards) router.Route {
	return g.FreeToAsk(here, func(w http.ResponseWriter, _ *http.Request, v access.Verified) { hello(w, v.Visitor) })
}

func orgAdmin(g access.Guards) router.Route {
	return g.OrgAdmin(here, func(w http.ResponseWriter, _ *http.Request, v access.OrgAdmin) { hello(w, v.Visitor) })
}

func platformAdmin(g access.Guards) router.Route {
	return g.PlatformAdmin(here, func(w http.ResponseWriter, _ *http.Request, v access.PlatformAdmin) { hello(w, v.Visitor) })
}

// ofAcme asks one more question, and hands its answer to the handler.
func ofAcme(g access.Guards) router.Route {
	guard := access.With(g, "members of acme", func(w http.ResponseWriter, _ *http.Request, v access.Verified) (string, bool) {
		if v.User.OrgSlug != "acme" {
			http.Error(w, "nothing here", http.StatusNotFound)
			return "", false
		}
		return "hello ", true
	})
	return guard(here, func(w http.ResponseWriter, _ *http.Request, v access.Verified, found string) {
		_, _ = io.WriteString(w, found+v.User.Email)
	})
}

func TestGuards(t *testing.T) {
	guards := guardsWith(t, accesstest.Cerbos{})
	const home, onboarding = "/my", "/my/onboarding"
	for _, tc := range []struct {
		guard func(access.Guards) router.Route
		want  []string
	}{
		// signed out, not verified, no Org, waiting, member, Org admin, admin of none, Platform Admin
		{signedIn, []string{"login", "in", "in", "in", "in", "in", "in", "in"}},
		{unverified, []string{"login", "in", onboarding, onboarding, home, home, onboarding, onboarding}},
		{verified, []string{"login", "/verify", "in", "in", "in", "in", "in", "in"}},
		{unaffiliated, []string{"login", "/verify", "in", "in", home, home, "in", "in"}},
		{freeToAsk, []string{"login", "/verify", "in", onboarding, home, home, "in", "in"}},
		{orgAdmin, []string{"login", "/verify", "403", "403", "403", "in", onboarding, "403"}},
		{platformAdmin, []string{"login", "/verify", "403", "403", "403", "403", "403", "in"}},
		{ofAcme, []string{"login", "/verify", "404", "404", "in", "in", "404", "404"}},
	} {
		row := tc.guard(guards)
		for i, visitor := range visitors {
			if got := outcome(ask(row, visitor), visitor); got != tc.want[i] {
				t.Errorf("%q, %s: %s, want %s", row.Audience, visitor, got, tc.want[i])
			}
		}
	}
}

func TestRowsWithoutAGuard(t *testing.T) {
	guards := guardsWith(t, accesstest.Cerbos{})
	served := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }
	for _, row := range []router.Route{guards.Anyone(here, served), guards.ChecksItself("those who know the word", here, served)} {
		for _, visitor := range visitors {
			if got := ask(row, visitor); got.Code != http.StatusTeapot {
				t.Errorf("%q, %s: %d", row.Audience, visitor, got.Code)
			}
		}
	}
}

func TestSignupCanBeClosed(t *testing.T) {
	guards := guardsWith(t, accesstest.Cerbos{})
	row := guards.AnyoneWhileSignupIsOpen(here, func(http.ResponseWriter, *http.Request) {})
	for value, open := range map[string]bool{
		"": true, "true": true, " ON ": true, "1": true, "not-a-bool": true,
		"false": false, "Off": false, "no": false, "0": false,
	} {
		t.Setenv("ANYONE_CAN_CREATE_ACCOUNT", value)
		want := http.StatusNotFound
		if open {
			want = http.StatusOK
		}
		if got := ask(row, "signed out").Code; got != want || access.SignupIsOpen() != open {
			t.Errorf("%q: %d and open %v, want %d and %v", value, got, access.SignupIsOpen(), want, open)
		}
	}
}

func TestConsolesStayClosedWhileCerbosDoesNotAnswer(t *testing.T) {
	down := accesstest.Cerbos{Decide: func(*access.User, string, string, map[string]interface{}, string) (bool, error) {
		return true, errors.New("down")
	}}
	for name, authorizer := range map[string]access.Authorizer{"down": down, "missing": nil} {
		guards := guardsWith(t, authorizer)
		for _, guard := range []func(access.Guards) router.Route{orgAdmin, platformAdmin} {
			row := guard(guards)
			for i, visitor := range visitors {
				want := []string{"login", "/verify", "502", "502", "502", "502", "502", "502"}[i]
				if got := outcome(ask(row, visitor), visitor); got != want {
					t.Errorf("%s, %q, %s: %s, want %s", name, row.Audience, visitor, got, want)
				}
			}
		}
	}
}

func TestWhatCerbosIsAsked(t *testing.T) {
	type question struct {
		email, kind, id string
		about           map[string]interface{}
		action          string
	}
	var asked []question
	guards := guardsWith(t, accesstest.Cerbos{Decide: func(user *access.User, kind, id string, about map[string]interface{}, action string) (bool, error) {
		asked = append(asked, question{user.Email, kind, id, about, action})
		return true, nil
	}})
	ask(orgAdmin(guards), "member")
	ask(platformAdmin(guards), "Platform Admin")
	want := []question{
		{"member@acme.test", "org_admin_console", "org-admin-console", map[string]interface{}{"orgSlug": "acme"}, "access"},
		{"admin@example.com", "platform_admin_console", "platform-admin-console", nil, "access"},
	}
	if !reflect.DeepEqual(asked, want) {
		t.Fatalf("asked %+v, want %+v", asked, want)
	}
}

type brokenRequests struct{ affiliation.Store }

func (brokenRequests) FindPendingJoinRequestByUser(context.Context, string) (*affiliation.JoinRequest, error) {
	return nil, errors.New("database down")
}

func TestNobodyIsFreeToAskWhileRequestsCannotBeRead(t *testing.T) {
	people := accesstest.PeopleAsGiven(now, users)
	members := affiliation.New(people, brokenRequests{affiliation.NewMemoryStore()}, nil, clock, nil)
	got := ask(freeToAsk(access.New(people, members, nil, clock)), "no Org")
	if got.Code != http.StatusInternalServerError || strings.Contains(got.Body.String(), "database") {
		t.Fatalf("answer = %d %q", got.Code, got.Body.String())
	}
}

func TestAPICaller(t *testing.T) {
	guards := guardsWith(t, nil)
	for _, visitor := range append(visitors, "nobody we know") {
		status, body := http.StatusOK, "hello "+email(visitor)
		switch visitor {
		case "signed out", "nobody we know":
			status, body = http.StatusUnauthorized, "unauthorized\n"
		case "not verified":
			status, body = http.StatusForbidden, "email verification required\n"
		}
		got := ask(guards.Anyone(here, func(w http.ResponseWriter, r *http.Request) {
			if caller, ok := guards.APICaller(w, r); ok {
				hello(w, caller.Visitor)
			}
		}), visitor)
		if got.Code != status || got.Body.String() != body {
			t.Errorf("%s: %d %q, want %d %q", visitor, got.Code, got.Body.String(), status, body)
		}
	}
}

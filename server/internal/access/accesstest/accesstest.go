// Package accesstest lets the tests of an area come in as somebody. The guards are the real
// ones: give them People and Cerbos, and put a session in the cookie "attesta_session".
//
//	guards := access.New(accesstest.People(now, map[string]access.User{
//		"member": {Email: "m@acme.test", OrgSlug: "acme", RoleSlugs: []string{"operator"}},
//		"admin":  {Email: "a@acme.test", OrgSlug: "acme", RoleSlugs: []string{"org-admin"}},
//	}), members, accesstest.Cerbos{}, clock)
//	request.AddCookie(&http.Cookie{Name: "attesta_session", Value: "member"})
//
// The Platform Admin is not among the people: see PlatformAdminSession.
package accesstest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
)

// People knows users by their session, which lasts a day from now. All of them have
// confirmed their email, whatever EmailVerified says.
func People(now time.Time, users map[string]access.User) *identitytest.Store {
	find := func(session string) (identity.User, error) {
		user, ok := users[strings.TrimSpace(session)]
		if !ok {
			return identity.User{}, identity.ErrUnauthorized
		}
		person := access.ForAffiliation(&user)
		person.IsPlatformAdmin = false // identity never says so
		return person, nil
	}
	return &identitytest.Store{
		GetSessionFunc: func(_ context.Context, session string) (identity.Session, error) {
			user, err := find(session)
			if err != nil {
				return identity.Session{}, err
			}
			return identitytest.Session(session, user.ID, now.Add(24*time.Hour)), nil
		},
		GetCurrentUserFunc: func(_ context.Context, session string) (identity.User, error) { return find(session) },
	}
}

// PeopleAsGiven is People for tests in which somebody has not confirmed their email.
func PeopleAsGiven(now time.Time, users map[string]access.User) *identitytest.Store {
	people := People(now, users)
	people.RespectEmailVerified = true
	return people
}

// Cerbos opens the consoles as the policies in cerbos/ do, unless Decide is set.
type Cerbos struct {
	Decide func(user *access.User, kind, id string, about map[string]interface{}, action string) (bool, error)
}

func (c Cerbos) CanAccess(_ context.Context, user *access.User, kind, id string, about map[string]interface{}, action string) (bool, error) {
	if c.Decide != nil {
		return c.Decide(user, kind, id, about, action)
	}
	if user == nil || action != "access" {
		return false, nil
	}
	switch kind {
	case "platform_admin_console":
		return user.IsPlatformAdmin, nil
	case "org_admin_console":
		return slices.Contains(user.RoleSlugs, "org-admin") || slices.Contains(user.RoleSlugs, "org_admin"), nil
	default:
		return false, nil
	}
}

// PlatformAdminSession is what the cookie of the Platform Admin holds. It panics when the
// test has not set ADMIN_EMAIL and ADMIN_PASSWORD.
func PlatformAdminSession() string {
	return platformAdmin().Session.Secret
}

// PlatformAdmin is the user whom that cookie signs in.
func PlatformAdmin() *access.User {
	return platformAdmin().User
}

func platformAdmin() access.Visitor {
	guards := access.New(nil, nil, nil, time.Now)
	answer := httptest.NewRecorder()
	if err := guards.StartPlatformAdminSession(answer, httptest.NewRequest(http.MethodPost, "/login", nil)); err != nil {
		panic(err)
	}
	signedIn := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, cookie := range answer.Result().Cookies() {
		signedIn.AddCookie(cookie)
	}
	visitor, err := guards.Visitor(signedIn)
	if err != nil {
		panic(err)
	}
	return visitor
}

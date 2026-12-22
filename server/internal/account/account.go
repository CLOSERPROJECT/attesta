// Package account is how somebody gets in: signing in and up, confirming the email,
// invitations and password reset. It also tells the site what to say to a visitor who is in.
package account

import (
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

type Pages struct {
	site        *page.Site
	people      identity.Store
	affiliation *affiliation.Affiliation
	guards      access.Guards
	turnstile   Turnstile
	now         func() time.Time
}

func New(site *page.Site, people identity.Store, affiliation *affiliation.Affiliation, guards access.Guards, turnstile Turnstile, now func() time.Time) Pages {
	return Pages{site: site, people: people, affiliation: affiliation, guards: guards, turnstile: turnstile, now: now}
}

func (s Pages) verification() *emailVerification {
	return newEmailVerification(s.people)
}

type loginView struct {
	page.Base
	Next         string
	Email        string
	ErrorKey     string
	Confirmation string
	ShowSignup   bool
}

type signupView struct {
	page.Base
	Email    string
	Name     string
	ErrorKey string
}

type inviteView struct {
	page.Base
	Token    string
	Email    string
	Org      string
	Roles    []string
	ErrorKey string
}

type resetRequestView struct {
	page.Base
	Email        string
	Confirmation string
	ErrorKey     string
}

type resetSetView struct {
	page.Base
	Token    string
	ErrorKey string
}

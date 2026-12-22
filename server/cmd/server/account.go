package main

import (
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

type accountPages struct {
	site        *page.Site
	people      identity.Store
	affiliation *affiliation.Affiliation
	guards      access.Guards
	turnstile   Turnstile
	now         func() time.Time
}

func newAccountPages(site *page.Site, people identity.Store, affiliation *affiliation.Affiliation, guards access.Guards, turnstile Turnstile, now func() time.Time) accountPages {
	return accountPages{site: site, people: people, affiliation: affiliation, guards: guards, turnstile: turnstile, now: now}
}

func (s accountPages) verification() *EmailVerification {
	return NewEmailVerification(s.people)
}

type LoginView struct {
	page.Base
	Next         string
	Email        string
	ErrorKey     string
	Confirmation string
	ShowSignup   bool
}

type SignupView struct {
	page.Base
	Email    string
	Name     string
	ErrorKey string
}

type InviteView struct {
	page.Base
	Token    string
	Email    string
	Org      string
	Roles    []string
	ErrorKey string
}

type ResetRequestView struct {
	page.Base
	Email        string
	Confirmation string
	ErrorKey     string
}

type ResetSetView struct {
	page.Base
	Token    string
	ErrorKey string
}

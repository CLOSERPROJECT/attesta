package main

import (
	"context"
	"net/http"

	"github.com/CLOSERPROJECT/attesta/server/internal/router"
)

type Visitor struct {
	User    *AccountUser
	Session *IdentitySession
}

// A handler asks for one of these, so it cannot stand in a row that lets in more people.
// Only this file and tests may make them.
type (
	SignedIn      struct{ Visitor }
	Verified      struct{ Visitor }
	PlatformAdmin struct{ Visitor }
)

// Guards makes the rows of the route table. Each method is one kind of audience.
type Guards struct{ server *Server }

func (g Guards) Anyone(pattern string, h http.HandlerFunc) router.Route {
	return router.Row("anyone", pattern, h)
}

// AnyoneWhileSignupIsOpen answers 404 when ANYONE_CAN_CREATE_ACCOUNT is false.
func (g Guards) AnyoneWhileSignupIsOpen(pattern string, h http.HandlerFunc) router.Route {
	return router.Row("anyone, while sign-up is open", pattern, h, g.signupIsOpen)
}

func (g Guards) SignedIn(pattern string, h func(http.ResponseWriter, *http.Request, SignedIn)) router.Route {
	return router.Row("anyone signed in", pattern, given(h), g.signedIn)
}

// Unverified sends those who already confirmed their email to where they belong.
func (g Guards) Unverified(pattern string, h func(http.ResponseWriter, *http.Request, SignedIn)) router.Route {
	return router.Row("signed in, email not verified yet", pattern, given(h), g.signedIn, g.unverified)
}

func (g Guards) Verified(pattern string, h func(http.ResponseWriter, *http.Request, Verified)) router.Route {
	return router.Row("signed in, email verified", pattern, given(h), g.verified)
}

func (g Guards) PlatformAdmin(pattern string, h func(http.ResponseWriter, *http.Request, PlatformAdmin)) router.Route {
	return router.Row("the Platform Admin", pattern, given(h), g.verified, g.platformAdmin)
}

// ChecksItself lets everybody through to the handler, which turns away those that
// audience does not name.
func (g Guards) ChecksItself(audience, pattern string, h http.HandlerFunc) router.Route {
	return router.Row(audience, pattern, h)
}

func (g Guards) signupIsOpen(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	if !anyoneCanCreateAccount() {
		http.NotFound(w, r)
		return nil, false
	}
	return r, true
}

func (g Guards) signedIn(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	user, session, ok := g.server.requireAuthenticatedPage(w, r)
	if !ok {
		return nil, false
	}
	return remember(r, SignedIn{Visitor{user, session}}), true
}

func (g Guards) unverified(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	user := remembered[SignedIn](r).User
	if g.server.emailVerificationService().AllowsAppAccess(*user) {
		http.Redirect(w, r, g.server.verifiedLandingPath(user, ""), http.StatusSeeOther)
		return nil, false
	}
	return r, true
}

func (g Guards) verified(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	user, session, ok := g.server.requireVerifiedPage(w, r)
	if !ok {
		return nil, false
	}
	return remember(r, Verified{Visitor{user, session}}), true
}

func (g Guards) platformAdmin(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	visitor := remembered[Verified](r).Visitor
	allowed, err := g.server.canAccessPlatformAdminConsole(r.Context(), visitor.User)
	if err != nil {
		logAndHTTPError(w, r, http.StatusBadGateway, "cerbos check failed", err, "cerbos check failed for platform admin console")
		return nil, false
	}
	if !allowed {
		http.Error(w, "forbidden", http.StatusForbidden)
		return nil, false
	}
	return remember(r, PlatformAdmin{visitor}), true
}

type memory[T any] struct{}

func remember[T any](r *http.Request, found T) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), memory[T]{}, found))
}

// remembered panics when no check of the row found a T, so that such a row serves nobody.
func remembered[T any](r *http.Request) T {
	return r.Context().Value(memory[T]{}).(T)
}

func given[T any](h func(http.ResponseWriter, *http.Request, T)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { h(w, r, remembered[T](r)) }
}

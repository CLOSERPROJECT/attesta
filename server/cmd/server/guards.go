package main

import (
	"context"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/router"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

type Visitor struct {
	User    *AccountUser
	Session *identity.Session
}

// A handler asks for one of these, so it cannot stand in a row that lets in more people.
// Only this file and tests may make them.
type (
	SignedIn      struct{ Visitor }
	Verified      struct{ Visitor }
	OrgAdmin      struct{ Visitor }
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

// Unaffiliated sends members of an Organization home.
func (g Guards) Unaffiliated(pattern string, h func(http.ResponseWriter, *http.Request, Verified)) router.Route {
	return router.Row("signed in, email verified, in no Organization", pattern, given(h), g.verified, g.unaffiliated)
}

// FreeToAsk is Unaffiliated for those who are not waiting for an answer already. The
// others go back to where they can withdraw what they asked.
func (g Guards) FreeToAsk(pattern string, h func(http.ResponseWriter, *http.Request, Verified)) router.Route {
	return router.Row("signed in, email verified, in no Organization and with no request pending", pattern, given(h),
		g.verified, g.unaffiliated, g.nothingPending)
}

// OrgAdmin is for the Organization of the session. No address names another one.
func (g Guards) OrgAdmin(pattern string, h func(http.ResponseWriter, *http.Request, OrgAdmin)) router.Route {
	return router.Row("Organization admins, for their own Organization", pattern, given(h), g.verified, g.orgAdmin)
}

func (g Guards) PlatformAdmin(pattern string, h func(http.ResponseWriter, *http.Request, PlatformAdmin)) router.Route {
	return router.Row("the Platform Admin", pattern, given(h), g.verified, g.platformAdmin)
}

// ChecksItself lets everybody through to the handler, which turns away those that
// audience does not name.
func (g Guards) ChecksItself(audience, pattern string, h http.HandlerFunc) router.Route {
	return router.Row(audience, pattern, h)
}

// With makes a guard out of the verified sign-in and one more question. ask answers the
// request itself when it returns false.
func With[T any](g Guards, audience string,
	ask func(http.ResponseWriter, *http.Request, Verified) (T, bool),
) func(pattern string, h func(http.ResponseWriter, *http.Request, Verified, T)) router.Route {
	asked := func(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
		found, ok := ask(w, r, remembered[Verified](r))
		if !ok {
			return nil, false
		}
		return remember(r, found), true
	}
	return func(pattern string, h func(http.ResponseWriter, *http.Request, Verified, T)) router.Route {
		return router.Row(audience, pattern, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h(w, r, remembered[Verified](r), remembered[T](r))
		}), g.verified, asked)
	}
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

func (g Guards) unaffiliated(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	user := remembered[Verified](r).User
	if affiliation.IsAffiliated(identityUserForAffiliation(user)) {
		http.Redirect(w, r, page.HomePath, http.StatusSeeOther)
		return nil, false
	}
	return r, true
}

func (g Guards) nothingPending(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	user := remembered[Verified](r).User
	waiting, err := g.server.affiliation.Waiting(r.Context(), identityUserForAffiliation(user))
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load onboarding status", err, "failed to check pending affiliation for %s", user.Email)
		return nil, false
	}
	if waiting.Any() {
		http.Redirect(w, r, page.OnboardingPath, http.StatusSeeOther)
		return nil, false
	}
	return r, true
}

func (g Guards) orgAdmin(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	visitor := remembered[Verified](r).Visitor
	allowed, err := canAccessOrgAdminConsole(r.Context(), g.server.authorizer, visitor.User)
	if err != nil {
		page.Fail(w, r, http.StatusBadGateway, "cerbos check failed", err, "cerbos check failed for org admin console")
		return nil, false
	}
	if !allowed {
		http.Error(w, "forbidden", http.StatusForbidden)
		return nil, false
	}
	if !userHasOrganizationContext(visitor.User) {
		http.Redirect(w, r, page.OnboardingPath, http.StatusSeeOther)
		return nil, false
	}
	return remember(r, OrgAdmin{visitor}), true
}

func (g Guards) platformAdmin(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	visitor := remembered[Verified](r).Visitor
	allowed, err := canAccessPlatformAdminConsole(r.Context(), g.server.authorizer, visitor.User)
	if err != nil {
		page.Fail(w, r, http.StatusBadGateway, "cerbos check failed", err, "cerbos check failed for platform admin console")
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

// person keeps the ID empty when there is none. The questions about an affiliation want
// identityUserForAffiliation instead.
func (u *AccountUser) person() identity.User {
	return identity.User{
		ID:              strings.TrimSpace(u.IdentityUserID),
		Email:           strings.TrimSpace(u.Email),
		OrgSlug:         strings.TrimSpace(u.OrgSlug),
		RoleSlugs:       u.RoleSlugs,
		IsOrgAdmin:      userIsOrgAdmin(u),
		IsPlatformAdmin: u.IsPlatformAdmin,
		Status:          strings.TrimSpace(u.Status),
		EmailVerified:   u.EmailVerified,
	}
}

// accountUserOf is the way back from person. Signing in goes through
// accountUserFromIdentity, which makes nobody a Platform Admin.
func accountUserOf(person identity.User) *AccountUser {
	user := accountUserFromIdentity(person)
	user.IsPlatformAdmin = person.IsPlatformAdmin
	return user
}

func identityUserForAffiliation(user *AccountUser) identity.User {
	if user == nil {
		return identity.User{}
	}
	person := user.person()
	person.ID = firstNonEmpty(person.ID, person.Email)
	person.RoleSlugs = make([]string, 0, len(user.RoleSlugs))
	for _, slug := range user.RoleSlugs {
		slug = strings.TrimSpace(slug)
		if slug == "" || slug == "org-admin" || slug == "org_admin" {
			continue
		}
		person.RoleSlugs = append(person.RoleSlugs, slug)
	}
	return person
}

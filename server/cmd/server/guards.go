package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/router"
)

// Guards knows who a visitor is and who may come in. The methods that take a pattern make
// the rows of the route table, one method for each kind of audience.
type Guards struct {
	people      identity.Store
	affiliation *affiliation.Affiliation
	authorizer  Authorizer
	now         func() time.Time
}

func NewGuards(people identity.Store, members *affiliation.Affiliation, authorizer Authorizer, now func() time.Time) Guards {
	return Guards{people: people, affiliation: members, authorizer: authorizer, now: now}
}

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
	visitor, ok := g.visitorOrLogin(w, r)
	if !ok {
		return nil, false
	}
	return remember(r, SignedIn{visitor}), true
}

func (g Guards) visitorOrLogin(w http.ResponseWriter, r *http.Request) (Visitor, bool) {
	visitor, err := g.Visitor(r)
	if err != nil {
		http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return Visitor{}, false
	}
	return visitor, true
}

func (g Guards) unverified(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	visitor := remembered[SignedIn](r)
	if visitor.MayUseApp() {
		http.Redirect(w, r, g.Landing(visitor.User, ""), http.StatusSeeOther)
		return nil, false
	}
	return r, true
}

func (g Guards) verified(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	visitor, ok := g.visitorOrLogin(w, r)
	if !ok {
		return nil, false
	}
	if !visitor.MayUseApp() {
		http.Redirect(w, r, page.VerifyEmailPath, http.StatusSeeOther)
		return nil, false
	}
	return remember(r, Verified{visitor}), true
}

// APICaller is the check of Verified for a program: it answers 401 or 403 where a page
// would send the visitor elsewhere. When it returns false, the answer is written.
func (g Guards) APICaller(w http.ResponseWriter, r *http.Request) (Verified, bool) {
	visitor, err := g.Visitor(r)
	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return Verified{}, false
	}
	if !visitor.MayUseApp() {
		http.Error(w, "email verification required", http.StatusForbidden)
		return Verified{}, false
	}
	return Verified{visitor}, true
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
	waiting, err := g.affiliation.Waiting(r.Context(), identityUserForAffiliation(user))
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
	allowed, err := g.MayOpenOrgConsole(r.Context(), visitor.User)
	if err != nil {
		page.Fail(w, r, http.StatusBadGateway, "cerbos check failed", err, "cerbos check failed for org admin console")
		return nil, false
	}
	if !allowed {
		http.Error(w, "forbidden", http.StatusForbidden)
		return nil, false
	}
	if strings.TrimSpace(visitor.User.OrgSlug) == "" {
		http.Redirect(w, r, page.OnboardingPath, http.StatusSeeOther)
		return nil, false
	}
	return remember(r, OrgAdmin{visitor}), true
}

func (g Guards) platformAdmin(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	visitor := remembered[Verified](r).Visitor
	allowed, err := g.MayOpenPlatformConsole(r.Context(), visitor.User)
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

const (
	cerbosResourceOrgAdminConsole      = "org_admin_console"
	cerbosResourcePlatformAdminConsole = "platform_admin_console"

	cerbosActionAccess = "access"
)

func (g Guards) MayOpenPlatformConsole(ctx context.Context, user *AccountUser) (bool, error) {
	return g.mayOpen(ctx, user, cerbosResourcePlatformAdminConsole, "platform-admin-console", nil)
}

func (g Guards) MayOpenOrgConsole(ctx context.Context, user *AccountUser) (bool, error) {
	return g.mayOpen(ctx, user, cerbosResourceOrgAdminConsole, "org-admin-console", map[string]interface{}{
		"orgSlug": strings.TrimSpace(user.OrgSlug),
	})
}

func (g Guards) mayOpen(ctx context.Context, user *AccountUser, kind, id string, about map[string]interface{}) (bool, error) {
	if g.authorizer == nil {
		return false, errors.New("authorizer unavailable")
	}
	return g.authorizer.CanAccess(ctx, user, kind, id, about, cerbosActionAccess)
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

func anyoneCanCreateAccount() bool {
	return boolEnvOr("ANYONE_CAN_CREATE_ACCOUNT", true)
}

func boolEnvOr(key string, fallback bool) bool {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if raw == "" {
		return fallback
	}
	switch raw {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

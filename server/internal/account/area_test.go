package account

import (
	"net/http"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/router"
)

// testArea is the account pages behind the real guards. A test sets what it needs.
type testArea struct {
	identity    identity.Store
	affiliation *affiliation.Affiliation // nil: one that knows of no request and no invite
	authorizer  access.Authorizer
	site        *page.Site
	now         func() time.Time
	turnstile   Turnstile
}

func (a *testArea) nowUTC() time.Time {
	if a.now == nil {
		return time.Now().UTC()
	}
	return a.now().UTC()
}

func (a *testArea) guards() access.Guards {
	return access.New(a.identity, a.affiliation, a.authorizer, a.nowUTC)
}

func (a *testArea) pages() Pages {
	return New(a.site, a.identity, a.affiliation, a.guards(), a.turnstile, a.nowUTC)
}

// ServeHTTP repeats the account rows of cmd/server, which judges them in its route tests.
func (a *testArea) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if a.affiliation == nil {
		a.affiliation = affiliation.New(a.identity, affiliation.NewMemoryStore(), &mail.Recorder{}, a.now, nil)
	}
	is, on := a.guards(), a.pages()
	rows := []router.Route{
		is.Anyone("GET /login", on.LoginForm),
		is.Anyone("POST /login", on.Login),
		is.AnyoneWhileSignupIsOpen("GET /signup", on.SignupForm),
		is.AnyoneWhileSignupIsOpen("POST /signup", on.Signup),
		is.Anyone("POST /logout", on.Logout),

		is.Unverified("GET /verify", on.WaitForEmail),
		is.Unverified("POST /verify", on.SendEmailAgain),
		is.ChecksItself("anyone with the link from the verification email; once the email is verified, any secret will do",
			"GET /verify/confirm", on.ConfirmEmail),

		is.Anyone("GET /reset", on.ResetForm),
		is.Anyone("POST /reset", on.AskReset),
		router.MethodLast(is.ChecksItself("anyone with the link from the reset email; it is checked when the new password is sent",
			"GET,POST /reset/confirm", on.SetPassword)),

		is.Anyone("/invite/", nothingThere),
	}
	rows = append(rows, router.WithSlash(
		router.MethodLast(is.ChecksItself("anyone with a valid invitation link; it signs them in",
			"GET /invite/accept", on.AcceptInvite)),
		is.SignedIn("GET /invite/password", on.InvitePasswordForm),
		is.SignedIn("POST /invite/password", on.SetInvitePassword),
	)...)
	router.New(rows...).ServeHTTP(w, r)
}

func nothingThere(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }

func signupTemplates() string {
	return `
{{define "layout.html"}}{{if eq .Body "signup_body"}}{{template "signup_body" .}}{{end}}{{end}}
{{define "signup_body"}}SIGNUP {{.Email}} {{.ErrorKey}}{{end}}
{{define "signup.html"}}{{template "layout.html" .}}{{end}}
`
}

package main

import (
	"net/http"
	"slices"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/account"
	"github.com/CLOSERPROJECT/attesta/server/internal/admin"
	"github.com/CLOSERPROJECT/attesta/server/internal/onboarding"
	"github.com/CLOSERPROJECT/attesta/server/internal/organization"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/public"
	"github.com/CLOSERPROJECT/attesta/server/internal/router"
	"github.com/CLOSERPROJECT/attesta/server/internal/stages"
)

// pages is what the route table calls, by area.
type pages struct {
	site         *page.Site
	public       public.Pages
	account      account.Pages
	stages       stages.Pages
	organization organization.Pages
	onboarding   onboarding.Pages
	admin        admin.Pages
	app          func(http.ResponseWriter, *http.Request, access.Verified)
	orgAPI       http.Handler
}

// routeTable is every address the server answers, and who gets in. A row reads: who, at
// which address, gets which page.
//
// Addresses are written as for http.ServeMux: one that ends in "/" also takes everything
// below it, {$} takes that away again, and the most precise address wins. The rows inside
// WithSlash answer with and without "/" at the end.
//
// Where the page itself turns some visitors away, Only and ChecksItself say in words who
// is left.
//
// A row without a method takes any. A wrong method is refused once the visitor may come in:
// with MethodFirst already before the last check of the visitor, and with MethodLast by the
// page.
func routeTable(is access.Guards, on pages) []router.Route {
	return slices.Concat(
		openToAll(is, on),
		signingIn(is, on),
		myOrganization(is, on),
		platformAdmin(is, on),
		orgApp(is, on),
	)
}

func openToAll(is access.Guards, on pages) []router.Route {
	return []router.Route{
		is.Anyone("/{$}", on.public.Home),
		is.Anyone("GET /streams/public", on.public.StreamList),
		is.Anyone("GET /streams/{key}", on.public.Stream),
		is.Anyone("GET /streams/{key}/{$}", on.public.Stream),
		is.Anyone("GET /organization/logo/{slug...}", on.organization.PublicLogo),

		// The address on a product: /01/{gtin}/10/{lot}/21/{serial}. With /chain at the end,
		// what it was made from or what it went into.
		is.ChecksItself("anyone; what the product went into: only members of the Organization that issued the Passport, and the Platform Admin",
			"/01/", on.public.Passport),
		// A file of the Passport, if the Passport makes it public. Any other is 404 for everybody.
		is.Anyone("GET,HEAD /01/{gtin}/10/{lot}/21/{serial}/file/{sha256}", on.public.PassportFile),
		// The public keys that show who signed a Passport.
		is.Anyone("GET,HEAD /.well-known/did.json", on.public.DIDDocument),

		is.Anyone("GET /locale", on.site.SetLanguage),
		is.Anyone("/docs", apiDocs),
		is.Anyone("/docs/", apiDocs),
		is.Anyone("/static/", on.site.Assets),

		is.Anyone("GET /streams/", nothingHere),
		is.Anyone("/", nothingHere),
	}
}

func signingIn(is access.Guards, on pages) []router.Route {
	rows := []router.Route{
		is.Anyone("GET /login", on.account.LoginForm),
		is.Anyone("POST /login", on.account.Login),
		is.AnyoneWhileSignupIsOpen("GET /signup", on.account.SignupForm),
		is.AnyoneWhileSignupIsOpen("POST /signup", on.account.Signup),
		is.Anyone("POST /logout", on.account.Logout),

		is.Unverified("GET /verify", on.account.WaitForEmail),
		is.Unverified("POST /verify", on.account.SendEmailAgain),
		is.ChecksItself("anyone with the link from the verification email; once the email is verified, any secret will do",
			"GET /verify/confirm", on.account.ConfirmEmail),

		is.Anyone("GET /reset", on.account.ResetForm),
		is.Anyone("POST /reset", on.account.AskReset),
		router.MethodLast(is.ChecksItself("anyone with the link from the reset email; it is checked when the new password is sent",
			"GET,POST /reset/confirm", on.account.SetPassword)),
	}
	rows = append(rows, router.WithSlash(
		router.MethodLast(is.ChecksItself("anyone with a valid invitation link; it signs them in",
			"GET /invite/accept", on.account.AcceptInvite)),
		is.SignedIn("GET /invite/password", on.account.InvitePasswordForm),
		is.SignedIn("POST /invite/password", on.account.SetInvitePassword),
	)...)
	return append(rows, is.Anyone("/invite/", nothingHere))
}

func myOrganization(is access.Guards, on pages) []router.Route {
	ownStage := access.With(is, "members of the Stage's Organization", on.stages.Own)
	rows := router.WithSlash(
		is.Verified("/my", on.stages.Home),
		is.Verified("GET /my/home/your-turn", on.stages.YourTurn),
		is.Verified("GET /my/home/upcoming", on.stages.Upcoming),
		is.Verified("GET /my/home/join-requests", on.stages.JoinRequests),
		router.Only("signed in, email verified; only the Platform Admin gets the requests",
			is.Verified("GET /my/home/org-creation", on.stages.OrgCreationRequests)),

		ownStage("/my/streams/{stage}", on.stages.Stage),
		router.Only("members of the Stage's Organization with a role that starts this work",
			ownStage("POST /my/streams/{stage}/instance/start", on.stages.Start)),
		router.MethodLast(ownStage("GET /my/streams/{stage}/instance/{instance}", on.stages.OpenInstance)),

		is.Verified("GET /my/organization", on.organization.Landing),
		router.MethodFirst(is.OrgAdmin("GET /my/organization/profile", on.organization.Console)),
		router.MethodFirst(is.OrgAdmin("GET /my/organization/members", on.organization.Console)),
		is.OrgAdmin("GET /my/organization/roles", on.organization.Console),
		is.OrgAdmin("POST /my/organization/roles", on.organization.ChangeRoles),
		is.OrgAdmin("GET /my/organization/users", on.organization.ToProfile),
		// Every form of the profile and of the members posts here: the name and the logo, the
		// members, the invitations and the answers to requests to join.
		is.OrgAdmin("POST /my/organization/users", on.organization.ChangeOrganization),

		is.Unaffiliated("GET /my/onboarding", on.onboarding.Start),
		is.Unaffiliated("POST /my/onboarding", on.onboarding.Decide),
		is.FreeToAsk("GET /my/onboarding/join", on.onboarding.JoinForm),
		is.FreeToAsk("POST /my/onboarding/join", on.onboarding.Join),
		is.FreeToAsk("GET /my/onboarding/request-organization", on.onboarding.RequestForm),
		is.FreeToAsk("POST /my/onboarding/request-organization", on.onboarding.Request),
		is.Verified("POST /my/leave-organization", on.onboarding.Leave),
	)
	return append(rows,
		is.OrgAdmin("GET /my/organization/logo/{file...}", on.organization.Logo),

		is.Verified("/my/organization/logo", nothingForYou),
		is.Verified("/my/organization/logo/{$}", nothingForYou),
		ownStage("/my/streams/{stage}/", nothingInStage),
		is.Verified("/my/", nothingForYou),
	)
}

func platformAdmin(is access.Guards, on pages) []router.Route {
	rows := router.WithSlash(
		is.PlatformAdmin("GET /admin", on.admin.Landing),
		is.PlatformAdmin("GET /admin/organizations", on.admin.Organizations),
		// Every form of that page: the Organizations, the invitations to their admins and the
		// answers to requests for a new Organization.
		is.PlatformAdmin("POST /admin/organizations", on.admin.ChangeOrganizations),
		is.PlatformAdmin("GET /admin/streams/calculated/{stream}", on.admin.Stream),
		is.PlatformAdmin("POST /admin/streams/calculated/{stream}", on.admin.ChangeStream),
		is.PlatformAdmin("GET /admin/streams/org/{org}/{stage}", on.stages.ReadOnlyStage),
		is.PlatformAdmin("GET /admin/streams/org/{org}/{stage}/{instance}", on.stages.ReadOnlyInstance),
		is.PlatformAdmin("POST /admin/categories/{category}/subcategories", on.admin.ChangeSubcategories),
	)
	return append(rows,
		is.PlatformAdmin("GET /admin/organizations/logo/{file...}", on.organization.AnyLogo),
		is.PlatformAdmin("GET /admin/stages", on.admin.Stages),
		is.PlatformAdmin("GET /admin/streams", on.admin.Streams),
		is.PlatformAdmin("GET /admin/categories", on.admin.Categories),
		is.PlatformAdmin("POST /admin/categories", on.admin.ChangeCategories),

		is.PlatformAdmin("/admin/organizations/", nothingToRun),
		is.PlatformAdmin("/admin/organizations/logo", nothingToRun),
		is.PlatformAdmin("/admin/streams/", nothingToRun),
		is.PlatformAdmin("/admin/categories/", nothingToRun),
	)
}

func orgApp(is access.Guards, on pages) []router.Route {
	// One handler answers all of /api/org/ and makes these checks itself.
	api := func(audience, pattern string) router.Route {
		return router.MethodLast(is.ChecksItself(audience, pattern, on.orgAPI.ServeHTTP))
	}
	const (
		reads = "verified members, for their own Organization; the Platform Admin, for the one that ?org= names"
		works = "verified members with a role that the Task asks for, in their own Organization"
	)
	rows := router.WithSlash(
		api(reads, "GET,HEAD /api/org/streams"),
		api(reads, "GET,HEAD /api/org/domain"),
		api(reads, "GET,HEAD /api/org/timeline"),
		api(reads, "GET,HEAD /api/org/passports"),
		api(reads, "GET /api/org/events"),
		api(reads, "GET,HEAD /api/org/task-form"),
		api(reads, "GET,HEAD /api/org/task-recap"),
		api(reads, "GET,HEAD /api/org/input-candidates"),
		api(reads, "GET,HEAD /api/org/files/{file}"),
		api(reads, "GET,HEAD /api/org/artifacts/{artifact}"),

		// These POST a draft or a scanned code to ask about it, and store nothing.
		api(reads, "POST /api/org/task-form/numbering"),
		api(reads, "POST /api/org/qr-resolve"),
		api(reads, "POST /api/org/input-resolve"),

		api(works, "POST /api/org/commit"),
		api(works, "POST /api/org/files"),
	)
	return append(rows,
		// One empty shell for every verified visitor. What it shows comes from /api/org.
		router.MethodFirst(is.Verified("GET,HEAD /app", on.app)),
		router.MethodFirst(is.Verified("GET,HEAD /app/", on.app)),

		api("nobody: no such page, unless it is an address from above with %2F for a slash", "/api/org/"),
	)
}

// Below /my/ the rows for "no such page" have the checks of the area, so that a stranger is
// sent to the login and does not learn which addresses exist. Of /admin only the rows above
// do so; any other address there is 404 for everybody.
func nothingHere(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }

func nothingForYou(w http.ResponseWriter, r *http.Request, _ access.Verified) { http.NotFound(w, r) }

func nothingInStage(w http.ResponseWriter, r *http.Request, _ access.Verified, _ stages.Stage) {
	http.NotFound(w, r)
}

func nothingToRun(w http.ResponseWriter, r *http.Request, _ access.PlatformAdmin) {
	http.NotFound(w, r)
}

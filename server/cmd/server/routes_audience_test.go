package main

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/router"
)

// audience is what the words of a row in routes.go promise.
type audience struct {
	// in are the visitors that the checks of the row let through to the handler.
	in []string
	// inStage is instead of in for a row about one Stage: the same, for each Stage.
	inStage map[string][]string
	// served is for a row whose handler turns some of them away: requests, GET when they
	// name no method, and who gets what they ask for.
	served map[string][]string
}

func (a audience) letIn(address string) []string {
	if a.inStage == nil {
		return a.in
	}
	stage, _, _ := strings.Cut(strings.TrimPrefix(address, "/my/streams/"), "/")
	return a.inStage[stage]
}

var (
	nobody    = []string{}
	everybody = []string{"signed out", "not verified", "no Org", "member", "Org admin", "other Org", "Platform Admin"}
	signedIn  = everybody[1:]
	verified  = everybody[2:]
	ofStage   = map[string][]string{"acme-stage": {"member", "Org admin"}, "other-stage": {"other Org"}}
)

var audiences = map[string]audience{
	"anyone":                                        {in: everybody},
	"anyone, while sign-up is open":                 {in: everybody},
	"anyone signed in":                              {in: signedIn},
	"signed in, email not verified yet":             {in: []string{"not verified"}},
	"signed in, email verified":                     {in: verified},
	"signed in, email verified, in no Organization": {in: []string{"no Org", "Platform Admin"}},
	"signed in, email verified, in no Organization and with no request pending": {in: []string{"no Org", "Platform Admin"}},
	"members of the Stage's Organization":                                       {inStage: ofStage},
	"Organization admins, for their own Organization":                           {in: []string{"Org admin", "other Org"}},
	"the Platform Admin": {in: []string{"Platform Admin"}},

	"anyone; what the product went into: only members of the Organization that issued the Passport, and the Platform Admin": {
		in: everybody, served: map[string][]string{
			"{passport}":                      everybody,
			"{passport}/chain":                everybody,
			"{passport}/chain?direction=down": {"member", "Org admin", "Platform Admin"},
		},
	},
	"anyone with the link from the verification email": {
		in: everybody, served: map[string][]string{
			"/verify/confirm?{link}":     everybody,
			"/verify/confirm?{bad link}": nobody,
		},
	},
	"anyone with the link from the reset email; it is checked when the new password is sent": {
		in: everybody, served: map[string][]string{
			"/reset/confirm?{link}": everybody,
			"/reset/confirm":        nobody,
		},
	},
	"anyone with a valid invitation link; it signs them in": {
		in: everybody, served: map[string][]string{
			"/invite/accept?{invitation}&{link}":     everybody,
			"/invite/accept?{invitation}&{bad link}": nobody,
		},
	},
	"signed in, email verified; only the Platform Admin gets the requests": {
		in: verified, served: map[string][]string{
			"hx GET /my/home/org-creation": {"Platform Admin"},
		},
	},
	"members of the Stage's Organization with a role that starts this work": {
		inStage: ofStage, served: map[string][]string{
			"POST /my/streams/acme-stage/instance/start":  {"member"},
			"POST /my/streams/other-stage/instance/start": {"other Org"},
		},
	},
	"verified members, for their own Organization; the Platform Admin reads any; sending work also needs a role the Task asks for": {
		in: everybody, served: map[string][]string{
			"/api/org/domain?{item}": {"member", "Org admin", "Platform Admin"},
		},
	},
}

// TestAudiences asks for every address of TestRoutes with each handler replaced by one
// that answers everybody, so that a check inside a handler cannot hide a row that lets in
// too many. A new row needs an address there, and new words need a line above.
func TestAudiences(t *testing.T) {
	app := appUnderTest(t)
	const reached = 299
	stubbed := app
	rows := slices.Clone(app.rows)
	for i := range rows {
		rows[i].Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Row", strconv.Itoa(i))
			w.WriteHeader(reached)
		})
	}
	stubbed.Handler = router.New(rows...)

	asked := make([]bool, len(rows))
	for _, part := range routes {
		visitors, addresses, pinned := readRoutes(t, part.table)
		for _, address := range addresses {
			for _, method := range []string{"GET", "HEAD", "POST", "PUT", "DELETE"} {
				answers, err := rowFor(pinned[address], method)
				if err != nil {
					t.Fatalf("%s %s: %v", method, address, err)
				}
				in, row := nobody, -1
				for i, visitor := range visitors {
					got := stubbed.ask(t, visitor, method, address)
					if got.Code != reached {
						continue
					}
					in = append(in, visitor)
					row, _ = strconv.Atoi(got.Header().Get("Row"))
					turnedAway := slices.Contains([]string{"login", "401", "403"}, answers.gets[i])
					if turnedAway && audiences[rows[row].Audience].served == nil {
						t.Errorf("%s %s: the row lets in %s, whom the page then turns away", method, address, visitor)
					}
				}
				if row < 0 {
					continue
				}
				asked[row] = true
				if want := audiences[rows[row].Audience].letIn(address); !slices.Equal(in, want) {
					t.Errorf("%s %s is for %q, that is %q, but lets in %q", method, address, rows[row].Audience, want, in)
				}
			}
		}
	}
	for i, row := range rows {
		if _, known := audiences[row.Audience]; !known {
			t.Errorf("%v %s: nothing here says who %q are", row.Methods, row.Path, row.Audience)
		}
		if !asked[i] {
			t.Errorf("%v %s: no address in routes_test.go gets anybody in", row.Methods, row.Path)
		}
	}
	for words, audience := range audiences {
		for request, want := range audience.served {
			method, address := http.MethodGet, request
			if named, path, found := strings.Cut(request, " /"); found {
				method, address = named, "/"+path
			}
			var got []string
			for _, visitor := range everybody {
				if served(app.ask(t, visitor, method, address)) {
					got = append(got, visitor)
				}
			}
			if !slices.Equal(got, want) {
				t.Errorf("%q: %s serves %q, not %q", words, request, got, want)
			}
		}
	}
}

func served(answer *routeAnswer) bool {
	to := answer.Header().Get("Location")
	return answer.Code < 400 && !strings.HasPrefix(to, "/login") && !strings.HasPrefix(to, "/verify")
}

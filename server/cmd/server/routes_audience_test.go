package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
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
	"anyone":                            {in: everybody},
	"anyone, while sign-up is open":     {in: everybody},
	"anyone signed in":                  {in: signedIn},
	"signed in, email not verified yet": {in: []string{"not verified"}},
	"signed in, email verified":         {in: verified},
	"signed in, email verified, in no Organization; also the Platform Admin":                             {in: []string{"no Org", "Platform Admin"}},
	"signed in, email verified, in no Organization and with no request pending; also the Platform Admin": {in: []string{"no Org", "Platform Admin"}},
	"members of the Stage's Organization":                                                                {inStage: ofStage},
	"Organization admins, for their own Organization":                                                    {in: []string{"Org admin", "other Org"}},
	"the Platform Admin": {in: []string{"Platform Admin"}},

	"anyone; what the product went into: only members of the Organization that issued the Passport, and the Platform Admin": {
		in: everybody, served: map[string][]string{
			"{passport}":                      everybody,
			"{passport}/chain":                everybody,
			"{passport}/chain?direction=down": {"member", "Org admin", "Platform Admin"},
		},
	},
	"anyone with the link from the verification email; once the email is verified, any secret will do": {
		in: everybody, served: map[string][]string{
			"/verify/confirm?{link}":                                     everybody,
			"/verify/confirm?{bad link}":                                 nobody,
			"/verify/confirm?userId=confirmed@example.test&secret=wrong": everybody,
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
	"verified members, for their own Organization; the Platform Admin, for the one that ?org= names": {
		in: everybody, served: map[string][]string{
			"/api/org/streams":                                        {"member", "Org admin", "other Org"},
			"/api/org/streams?org=acme":                               {"member", "Org admin", "other Org", "Platform Admin"},
			"/api/org/domain?stream=acme-stage&instance=item-1":       {"member", "Org admin"},
			"/api/org/domain?{item}":                                  readersOfAcme,
			"/api/org/timeline?{item}":                                readersOfAcme,
			"/api/org/passports?{item}":                               readersOfAcme,
			"/api/org/events?{item}":                                  readersOfAcme,
			"/api/org/task-form?{photo}":                              readersOfAcme,
			"/api/org/task-recap?{start}":                             readersOfAcme,
			"/api/org/input-candidates?{input}":                       readersOfAcme,
			"/api/org/files/{file}?{item}":                            readersOfAcme,
			"/api/org/files/{file}?stream=acme-stage&instance=item-1": {"member", "Org admin"},
			"/api/org/artifacts/{artifact}?org=acme":                  readersOfAcme,
			"/api/org/artifacts/{artifact}":                           {"member", "Org admin"},
			"POST /api/org/task-form/numbering?{photo}":               readersOfAcme,
			"POST /api/org/qr-resolve?{photo}":                        readersOfAcme,
			"POST /api/org/input-resolve?org=acme":                    readersOfAcme,
		},
	},
	"verified members with a role that the Task asks for, in their own Organization": {
		in: everybody, served: map[string][]string{
			"POST /api/org/commit?org=acme&stream=acme-stage": {"member"},
			"POST /api/org/files?{photo}":                     {"member"},
		},
	},
	"nobody: no such page, unless it is an address from above with %2F for a slash": {
		in: everybody, served: map[string][]string{
			"/api/org/nope":             nobody,
			"/api/org/domain%2F?{item}": readersOfAcme,
		},
	},
}

var readersOfAcme = []string{"member", "Org admin", "Platform Admin"}

// work is what somebody sends who does a Task. Each visitor starts an instance of their own,
// or the second would be refused because it is there already.
var work = map[string]struct{ contentType, body string }{
	"/api/org/commit": {"application/json", `{"taskPath": "work/start", "value": {"id": "from-{visitor}"}, "mint": {"kind": "startingNew"}}`},
	"/api/org/files": {"multipart/form-data; boundary=x", strings.ReplaceAll(`--x
Content-Disposition: form-data; name="file"; filename="photo.png"
Content-Type: image/png

photo
--x--
`, "\n", "\r\n")},
}

type byRole struct{}

// uploadsByRole judges the role for an upload as Cerbos does, when the context has byRole.
// TestRoutes asks without it, so that every member gets as far as the missing file.
type uploadsByRole struct{ org.AllowAllAuthorizer }

func (uploadsByRole) AllowUpload(ctx context.Context, q org.AuthorizeUpload) (bool, error) {
	has := func(role string) bool { return slices.Contains(q.Operator.Roles, role) }
	return ctx.Value(byRole{}) == nil || slices.ContainsFunc(q.RolesAllowed, has), nil
}

// TestAudiences asks for every address of TestRoutes with each handler replaced by one
// that answers everybody, so that a check inside a handler cannot hide a row that lets in
// too many. A new row needs an address there, and new words need a line above. A row that
// checks nothing of what it says also needs a request in served.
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

	asked, askedForReal := make([]bool, len(rows)), map[string]bool{}
	for _, part := range routes {
		visitors, addresses, pinned := readRoutes(t, part.table)
		for _, address := range addresses {
			for _, method := range []string{"GET", "HEAD", "POST", "PUT", "DELETE"} {
				answers, err := rowFor(pinned[address], method)
				if err != nil {
					t.Fatalf("%s %s: %v", method, address, err)
				}
				toGET, err := rowFor(pinned[address], http.MethodGet)
				if err != nil {
					t.Fatalf("GET %s: %v", address, err)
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
					if wrong := wrongAboutMethods(rows[row].Methods, method, answers.gets[i], toGET.gets[i]); wrong != "" {
						t.Errorf("%s %s, %s: %v %s %s", method, address, visitor, rows[row].Methods, rows[row].Path, wrong)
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
	for words, audience := range audiences {
		for request := range audience.served {
			method, address := methodAndAddress(request)
			for _, visitor := range everybody {
				got := stubbed.ask(t, visitor, method, address)
				if got.Code != reached {
					continue
				}
				row, _ := strconv.Atoi(got.Header().Get("Row"))
				askedForReal[strings.TrimSuffix(rows[row].Path, "/{$}")] = true
				if rows[row].Audience != words {
					t.Errorf("%s stands here under %q, but its row is for %q", request, words, rows[row].Audience)
				}
			}
		}
	}
	for i, row := range rows {
		if audiences[row.Audience].served != nil && !askedForReal[strings.TrimSuffix(row.Path, "/{$}")] {
			t.Errorf("%v %s: the handler decides who gets in, and nothing in served asks it", row.Methods, row.Path)
		}
		if _, known := audiences[row.Audience]; !known {
			t.Errorf("%v %s: nothing here says who %q are", row.Methods, row.Path, row.Audience)
		}
		if !asked[i] {
			t.Errorf("%v %s: no address in routes_test.go gets anybody in", row.Methods, row.Path)
		}
	}
	for words, audience := range audiences {
		for request, want := range audience.served {
			method, address := methodAndAddress(request)
			var got []string
			for _, visitor := range everybody {
				if served(askToWork(t, app, visitor, method, address)) {
					got = append(got, visitor)
				}
			}
			if !slices.Equal(got, want) {
				t.Errorf("%q: %s serves %q, not %q", words, request, got, want)
			}
		}
	}
}

// wrongAboutMethods compares the methods of a row with what a visitor gets who is let in.
func wrongAboutMethods(methods []string, method, gets, getsWithGET string) string {
	refused := strings.HasPrefix(gets, "405")
	switch {
	case len(methods) > 0 && !slices.Contains(methods, method) && !strings.HasPrefix(gets, "4"):
		return "does not name the method, but serves it"
	case len(methods) > 0 && slices.Contains(methods, method) && refused:
		return "names the method, but refuses it"
	case len(methods) == 0 && (refused || gets == "404" && getsWithGET != "404"):
		return "takes any method, but refuses this one"
	}
	return ""
}

func methodAndAddress(request string) (method, address string) {
	if method, path, found := strings.Cut(request, " /"); found {
		return method, "/" + path
	}
	return http.MethodGet, request
}

// askToWork is ask with something in the body that can be done, by those with the role.
func askToWork(t *testing.T, app routesApp, visitor, method, address string) *routeAnswer {
	t.Helper()
	path, _, _ := strings.Cut(address, "?")
	send, known := work[path]
	if !known {
		return app.ask(t, visitor, method, address)
	}
	body := strings.ReplaceAll(send.body, "{visitor}", strings.ReplaceAll(visitor, " ", "-"))
	r := httptest.NewRequest(method, long(address), strings.NewReader(body))
	r = r.WithContext(context.WithValue(t.Context(), byRole{}, true))
	r.Header.Set("Content-Type", send.contentType)
	if visitor != "signed out" {
		r.AddCookie(&http.Cookie{Name: "attesta_session", Value: app.sessions[visitor]})
	}
	answer := &routeAnswer{ResponseRecorder: httptest.NewRecorder()}
	app.ServeHTTP(answer, r)
	return answer
}

func served(answer *routeAnswer) bool {
	to := answer.Header().Get("Location")
	// 422 is what the code that somebody scanned gets, not the visitor.
	return (answer.Code < 400 || answer.Code == http.StatusUnprocessableEntity) &&
		!strings.HasPrefix(to, "/login") && !strings.HasPrefix(to, "/verify")
}

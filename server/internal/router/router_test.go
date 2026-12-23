package router_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/router"
)

type trail struct{}

// check adds its name to the trail of the request, and refuses when the query names it.
func check(name string) router.Check {
	return func(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
		if r.URL.Query().Get("refuse") == name {
			http.Error(w, "refused by "+name, http.StatusForbidden)
			return nil, false
		}
		past, _ := r.Context().Value(trail{}).(string)
		return r.WithContext(context.WithValue(r.Context(), trail{}, past+name+" ")), true
	}
}

func page(name string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		past, _ := r.Context().Value(trail{}).(string)
		_, _ = w.Write([]byte(past + name))
	})
}

func TestRequests(t *testing.T) {
	rows := append(router.WithSlash(
		router.Row("anyone", "GET /form", page("form"), check("form guard")),
		router.Row("anyone", "POST /form", page("send"), check("send guard")),
	),
		router.Row("anyone", "/", page("rest")),
		router.Row("members", "GET /members/{name}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(r.PathValue("name")))
		}), check("session"), check("role")),
		router.MethodFirst(router.Row("members", "GET,HEAD /early", page("early"), check("session"), check("role"))),
		router.MethodFirst(router.Row("anyone", "GET /early/open", page("open"))),
		router.MethodLast(router.Row("members", "GET /late", page("late"), check("session"), check("role"))),
	)
	app := router.New(rows...)

	for _, tt := range []struct {
		name, method, address string
		status                int
		body                  string
	}{
		{"checks run in order before the handler", "GET", "/early", 200, "session role early"},
		{"each method has its own row and checks", "GET", "/form", 200, "form guard form"},
		{"each method has its own row and checks", "POST", "/form", 200, "send guard send"},
		{"also with a slash at the end", "GET", "/form/", 200, "form guard form"},
		{"also with a slash at the end", "POST", "/form/", 200, "send guard send"},
		{"a slash at the end is not a subtree", "GET", "/form/x", 200, "rest"},
		{"no method means any", "DELETE", "/x", 200, "rest"},
		{"HEAD is not GET", "HEAD", "/form", 405, "method not allowed"},
		{"several methods in one row", "HEAD", "/early", 200, "session role early"},
		{"the parts of an address reach the handler through the checks", "GET", "/members/a%2Fb", 200, "a/b"},

		{"the first refusal answers", "GET", "/members/a?refuse=session", 403, "refused by session"},
		{"the last check refuses too", "GET", "/members/a?refuse=role", 403, "refused by role"},
		{"a wrong method is refused after the checks", "POST", "/members/a?refuse=role", 403, "refused by role"},
		{"a wrong method that passes the checks", "POST", "/members/a", 405, "method not allowed"},
		{"a method without a row is checked like the first row", "PUT", "/form?refuse=form guard", 403, "refused by form guard"},
		{"a method without a row does not fall through to /", "PUT", "/form", 405, "method not allowed"},

		{"method first: before the last check", "POST", "/early?refuse=role", 405, "method not allowed"},
		{"method first: still after the others", "POST", "/early?refuse=session", 403, "refused by session"},
		{"method first: the right method is still checked", "GET", "/early?refuse=role", 403, "refused by role"},
		{"method first: without checks", "POST", "/early/open", 405, "method not allowed"},

		{"method last: the handler answers", "POST", "/late", 200, "session role late"},
		{"method last: after the checks", "POST", "/late?refuse=role", 403, "refused by role"},
	} {
		t.Run(tt.name+": "+tt.method+" "+tt.address, func(t *testing.T) {
			rec := httptest.NewRecorder()
			app.ServeHTTP(rec, httptest.NewRequest(tt.method, strings.ReplaceAll(tt.address, " ", "%20"), nil))
			if body := strings.TrimSpace(rec.Body.String()); rec.Code != tt.status || body != tt.body {
				t.Errorf("got %d %q, want %d %q", rec.Code, body, tt.status, tt.body)
			}
			if allow, set := rec.Header()["Allow"]; set {
				t.Errorf("Allow is %q, and we never send it", allow)
			}
		})
	}
}

func TestConnectToAnAddressWithAnEmptyPart(t *testing.T) {
	stage := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(r.PathValue("stage")))
	})
	app := router.New(
		router.Row("anyone", "/stages/{stage}/", stage),
		router.Row("anyone", "/stages/{stage}/items/{item}", stage),
		router.Row("anyone", "/", page("rest")),
	)
	for _, tt := range []struct {
		method, address string
		status          int
	}{
		{"CONNECT", "/stages//x", 404},
		{"CONNECT", "/stages//", 404},
		{"CONNECT", "/stages//items/1", 404},
		{"CONNECT", "/stages/a/x", 200},
		{"GET", "/stages//x", 301},
	} {
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.address, nil))
		if rec.Code != tt.status {
			t.Errorf("%s %s: got %d, want %d", tt.method, tt.address, rec.Code, tt.status)
		}
	}
}

func TestOnlyChangesNothingButTheWords(t *testing.T) {
	row := router.Row("members", "GET /x", page("x"), check("role"))
	only := router.Only("members with a role", row)
	if row.Audience != "members" || only.Audience != "members with a role" {
		t.Errorf("the audiences are %q and %q", row.Audience, only.Audience)
	}
	rec := httptest.NewRecorder()
	router.New(only).ServeHTTP(rec, httptest.NewRequest("GET", "/x?refuse=role", nil))
	if rec.Code != http.StatusForbidden {
		t.Errorf("got %d, but the checks still count", rec.Code)
	}
}

func TestTwoRowsForOneMethodAndAddress(t *testing.T) {
	for _, tt := range []struct {
		first, second string
		panics        bool
	}{
		{"GET /x", "GET /x", true},
		{"GET,HEAD /x", "HEAD /x", true},
		{"/x", "GET /x", true},
		{"GET /x", "/x", true},
		{"GET /x", "POST /x", false},
		{"GET /x", "GET /y", false},
	} {
		t.Run(tt.first+" and "+tt.second, func(t *testing.T) {
			defer func() {
				if got := recover(); (got != nil) != tt.panics {
					t.Errorf("recovered %v", got)
				}
			}()
			router.New(router.Row("", tt.first, page("1")), router.Row("", tt.second, page("2")))
		})
	}
}

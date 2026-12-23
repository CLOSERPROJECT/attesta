// Package router serves a table of rows: an address, the methods it takes, who it is
// for, and the checks that make that true.
package router

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// Check lets a request through, perhaps with more in its context, or answers it and
// returns false.
type Check func(http.ResponseWriter, *http.Request) (*http.Request, bool)

type Route struct {
	Methods  []string // empty: any method, the handler decides
	Path     string   // a ServeMux path, never with a method
	Audience string   // who gets in, in words
	Checks   []Check
	Handler  http.Handler

	wrongMethod wrongMethod
}

type wrongMethod int

const (
	refusedAfterChecks wrongMethod = iota
	refusedBeforeLastCheck
	refusedByHandler
)

// Row takes a pattern like "GET,HEAD /app", or only the path for any method.
func Row(audience, pattern string, h http.Handler, checks ...Check) Route {
	route := Route{Path: pattern, Audience: audience, Checks: checks, Handler: h}
	if methods, path, named := strings.Cut(pattern, " "); named {
		route.Methods, route.Path = strings.Split(methods, ","), path
	}
	return route
}

// MethodFirst refuses a wrong method before the last check of the row is made.
func MethodFirst(row Route) Route {
	row.wrongMethod = refusedBeforeLastCheck
	return row
}

// MethodLast leaves a wrong method to the handler, for one that looks at more than the
// method before it refuses, or refuses in words of its own.
func MethodLast(row Route) Route {
	row.wrongMethod = refusedByHandler
	return row
}

// Only corrects the audience of a row whose handler turns away some of those the checks
// let in.
func Only(audience string, row Route) Route {
	row.Audience = audience
	return row
}

// WithSlash serves the rows at their address and at the same address with "/" at the end.
func WithSlash(rows ...Route) []Route {
	both := slices.Clone(rows)
	for _, row := range rows {
		row.Path += "/{$}"
		both = append(both, row)
	}
	return both
}

// New panics when two rows want the same method at the same address. A request runs the
// checks of its row, then the method is judged, then the handler runs. A method that no
// row of the address names is refused with 405, after the checks of the first of them,
// unless MethodFirst or MethodLast says otherwise about that one.
func New(rows ...Route) http.Handler {
	at := map[string][]Route{}
	for _, row := range rows {
		for _, other := range at[row.Path] {
			if overlap(row.Methods, other.Methods) {
				panic(fmt.Sprintf("router: two rows for %v %s", row.Methods, row.Path))
			}
		}
		at[row.Path] = append(at[row.Path], row)
	}
	// ServeMux never hears about methods. With "GET /x" in it, a POST would fall through
	// to the row for "/", past the checks of /x, and get 404 instead of 405.
	mux := http.NewServeMux()
	for path, rows := range at {
		mux.Handle(path, address(rows))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// ServeMux sends "/a//b" to "/a/b", except for CONNECT. There it finds a row but loses
		// the empty part, and PathValue panics.
		if r.Method == http.MethodConnect && strings.Contains(r.URL.EscapedPath(), "//") {
			http.NotFound(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func overlap(a, b []string) bool {
	return len(a) == 0 || len(b) == 0 || slices.ContainsFunc(a, func(method string) bool {
		return slices.Contains(b, method)
	})
}

// address is the rows of one path.
type address []Route

func (rows address) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	row, allowed := rows[0], false
	for _, candidate := range rows {
		if len(candidate.Methods) == 0 || slices.Contains(candidate.Methods, r.Method) {
			row, allowed = candidate, true
			break
		}
	}
	for i, check := range row.Checks {
		if !allowed && row.wrongMethod == refusedBeforeLastCheck && i == len(row.Checks)-1 {
			break
		}
		next, ok := check(w, r)
		if !ok {
			return
		}
		r = next
	}
	if !allowed && row.wrongMethod != refusedByHandler {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	row.Handler.ServeHTTP(w, r)
}

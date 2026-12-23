package page_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func TestNextPathStaysOnTheSite(t *testing.T) {
	fallback := "/home"
	for _, tc := range []struct {
		raw, want string
	}{
		{"", fallback},
		{"  /ok  ", "/ok"},
		{"/login?x=1", "/login?x=1"},
		{"//evil", fallback},
		{"https://evil.example/", fallback},
		{"login", fallback},
		{`/\evil.example`, fallback},
		{"/\t/evil.example", fallback},
		{"/ok\r\nSet-Cookie: x=1", fallback},
		{"/a/b\\c", fallback},
	} {
		if got := page.NextPath(httptest.NewRequest(http.MethodGet, "/locale?"+url.Values{"next": {tc.raw}}.Encode(), nil), fallback); got != tc.want {
			t.Fatalf("NextPath(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestNextPath(t *testing.T) {
	fallback := "/home"
	for _, tc := range []struct {
		name, method, rawQuery, want string
	}{
		{"empty uses fallback", http.MethodGet, "", fallback},
		{"relative path", http.MethodGet, "next=/login", "/login"},
		{"rejects absolute URL", http.MethodGet, "next=https://evil.example/", fallback},
		{"rejects protocol-relative", http.MethodGet, "next=//evil.example/", fallback},
		{"rejects backslash host", http.MethodGet, "next=%2F%5Cevil.example", fallback},
		{"trims whitespace", http.MethodGet, "next=%20%2Fmy%20", "/my"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/locale?"+tc.rawQuery, nil)
			if got := page.NextPath(req, fallback); got != tc.want {
				t.Fatalf("NextPath() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLanguageLinkLeadsToAPageToGet(t *testing.T) {
	site := pagetest.SiteOf("")
	for _, req := range []*http.Request{nil, {URL: nil}} {
		if got := site.Base(req, "").LocaleNext; got != "/" {
			t.Fatalf("nil/URL-less request = %q, want /", got)
		}
	}
	get := httptest.NewRequest(http.MethodGet, "/login?x=1", nil)

	postFromPage := httptest.NewRequest(http.MethodPost, "/admin/orgs/acme/delete", nil)
	postFromPage.Header.Set("Referer", "http://example.com/admin?q=acme")

	postFromElsewhere := httptest.NewRequest(http.MethodPost, "/login", nil)
	postFromElsewhere.Header.Set("Referer", "https://evil.example/phish")

	postNoReferer := httptest.NewRequest(http.MethodPost, "/login", nil)

	htmx := httptest.NewRequest(http.MethodGet, "/streams/demo/rows?page=2", nil)
	htmx.Header.Set("HX-Request", "true")
	htmx.Header.Set("HX-Current-URL", "http://example.com/streams/demo?page=2")

	for _, tc := range []struct {
		name string
		req  *http.Request
		want string
	}{
		{"GET uses request URI", get, "/login?x=1"},
		{"empty RequestURI", &http.Request{URL: &url.URL{}}, "/"},
		{"protocol-relative", httptest.NewRequest(http.MethodGet, "//evil.example/path", nil), "/"},
		{"non-path", &http.Request{URL: &url.URL{Path: "login"}}, "/"},
		{"POST returns to the referring page", postFromPage, "/admin?q=acme"},
		{"POST ignores foreign referer", postFromElsewhere, "/"},
		{"POST without referer", postNoReferer, "/"},
		{"HTMX uses the page URL, not the fragment", htmx, "/streams/demo?page=2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := site.Base(tc.req, "").LocaleNext; got != tc.want {
				t.Fatalf("LocaleNext = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIsHTMXRequest(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("HX-Request", "TrUe")
	if !page.IsHTMX(req) {
		t.Fatal("expected HX-Request header to be case-insensitive true")
	}

	notHTMX := httptest.NewRequest(http.MethodGet, "/", nil)
	notHTMX.Header.Set("HX-Request", "false")
	if page.IsHTMX(notHTMX) {
		t.Fatal("expected HX-Request false to return false")
	}

	missing := httptest.NewRequest(http.MethodGet, "/", nil)
	if page.IsHTMX(missing) {
		t.Fatal("expected missing HX-Request header to return false")
	}
}

func TestSwapsLooksAtTheTarget(t *testing.T) {
	for _, tc := range []struct {
		htmx, target        string
		categories, console bool
	}{
		{"", "platform-admin-categories", false, false},
		{"", "admin-console", false, false},
		{"true", "admin-console", false, true},
		{"true", "", false, true},
		{"true", " platform-admin-categories ", true, false},
	} {
		r := httptest.NewRequest(http.MethodGet, "/admin/categories", nil)
		r.Header.Set("HX-Request", tc.htmx)
		r.Header.Set("HX-Target", tc.target)
		if got := page.Swaps(r, "platform-admin-categories"); got != tc.categories {
			t.Errorf("%+v: Swaps = %v", tc, got)
		}
		if got := page.SwapsConsole(r); got != tc.console {
			t.Errorf("%+v: SwapsConsole = %v", tc, got)
		}
	}
	if page.Swaps(nil, "") || page.SwapsConsole(nil) {
		t.Error("no request swaps nothing")
	}
}

func TestNextPathPrefersThePostedForm(t *testing.T) {
	for form, want := range map[string]string{"next=/posted": "/posted", "next=": "/asked", "next=//evil": "/home"} {
		r := httptest.NewRequest(http.MethodPost, "/login?next=/asked", strings.NewReader(form))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if got := page.NextPath(r, "/home"); got != want {
			t.Errorf("form %q: NextPath = %q, want %q", form, got, want)
		}
	}
}

func TestHomeOrFollowsNothingButTheHome(t *testing.T) {
	for next, want := range map[string]string{
		"":                     "/fallback",
		" /my ":                "/my",
		"/my/":                 "/my",
		"/my/organization":     "/fallback",
		"https://evil.example": "/fallback",
	} {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(url.Values{"next": {next}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if got := page.HomeOr(r, "/fallback"); got != want {
			t.Errorf("HomeOr with next=%q = %q, want %q", next, got, want)
		}
	}
}

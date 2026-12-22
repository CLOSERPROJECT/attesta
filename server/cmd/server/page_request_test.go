package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestSafeRelativePath(t *testing.T) {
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
		if got := safeRelativePath(tc.raw, fallback); got != tc.want {
			t.Fatalf("safeRelativePath(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestLocaleNextFromRequest(t *testing.T) {
	for _, req := range []*http.Request{nil, {URL: nil}} {
		if got := localeNextFromRequest(req); got != "/" {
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
			if got := localeNextFromRequest(tc.req); got != tc.want {
				t.Fatalf("localeNextFromRequest() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSafeNextPath(t *testing.T) {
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
			if got := safeNextPath(req, fallback); got != tc.want {
				t.Fatalf("safeNextPath() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIsHTMXRequest(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("HX-Request", "TrUe")
	if !isHTMXRequest(req) {
		t.Fatal("expected HX-Request header to be case-insensitive true")
	}

	notHTMX := httptest.NewRequest(http.MethodGet, "/", nil)
	notHTMX.Header.Set("HX-Request", "false")
	if isHTMXRequest(notHTMX) {
		t.Fatal("expected HX-Request false to return false")
	}

	missing := httptest.NewRequest(http.MethodGet, "/", nil)
	if isHTMXRequest(missing) {
		t.Fatal("expected missing HX-Request header to return false")
	}
}

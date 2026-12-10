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
	req := httptest.NewRequest(http.MethodGet, "/login?x=1", nil)
	if got := localeNextFromRequest(req); got != "/login?x=1" {
		t.Fatalf("RequestURI = %q", got)
	}
	for _, tc := range []struct {
		name string
		req  *http.Request
	}{
		{"empty RequestURI", &http.Request{URL: &url.URL{}}},
		{"protocol-relative", httptest.NewRequest(http.MethodGet, "//evil.example/path", nil)},
		{"non-path", &http.Request{URL: &url.URL{Path: "login"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := localeNextFromRequest(tc.req); got != "/" {
				t.Fatalf("localeNextFromRequest() = %q, want /", got)
			}
		})
	}
}

func TestHandleLocaleMethodNotAllowed(t *testing.T) {
	server := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/locale?lang=en", nil)
	rec := httptest.NewRecorder()
	server.handleLocale(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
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

func TestHandleLocaleSetsCookieAndRedirects(t *testing.T) {
	server := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/locale?lang=en&next=/login", nil)
	rec := httptest.NewRecorder()

	server.handleLocale(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if loc := rec.Header().Get("Location"); loc != "/login" {
		t.Fatalf("Location = %q, want /login", loc)
	}
	set := rec.Result().Cookies()
	var locale *http.Cookie
	for _, c := range set {
		if c.Name == localeCookie {
			locale = c
			break
		}
	}
	if locale == nil {
		t.Fatal("missing PARAGLIDE_LOCALE cookie")
	}
	if locale.Value != "en" {
		t.Fatalf("cookie value = %q, want en", locale.Value)
	}
	if locale.Path != "/" {
		t.Fatalf("cookie Path = %q, want /", locale.Path)
	}
	if locale.MaxAge != localeCookieMaxAge {
		t.Fatalf("cookie MaxAge = %d, want %d", locale.MaxAge, localeCookieMaxAge)
	}
	if locale.HttpOnly {
		t.Fatal("locale cookie must not be HttpOnly")
	}
	if locale.SameSite != http.SameSiteLaxMode {
		t.Fatalf("SameSite = %v, want Lax", locale.SameSite)
	}
}

func TestHandleLocaleRejectsBadLang(t *testing.T) {
	server := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/locale?lang=fr&next=/login", nil)
	rec := httptest.NewRecorder()

	server.handleLocale(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if loc := rec.Header().Get("Location"); loc != "/login" {
		t.Fatalf("Location = %q, want /login", loc)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == localeCookie {
			t.Fatalf("unexpected locale cookie for bad lang: %+v", c)
		}
	}
}

func TestHandleLocaleSanitizesNext(t *testing.T) {
	server := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/locale?lang=it&next=https://evil.example/phish", nil)
	rec := httptest.NewRecorder()

	server.handleLocale(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if loc := rec.Header().Get("Location"); loc != "/" {
		t.Fatalf("Location = %q, want /", loc)
	}
}

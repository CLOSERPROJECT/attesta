package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestHandleLocaleMethodNotAllowed(t *testing.T) {
	server := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/locale?lang=en", nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestHandleLocaleSetsCookieAndRedirects(t *testing.T) {
	server := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/locale?lang=en&next=/login", nil)
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if loc := rec.Header().Get("Location"); loc != "/login" {
		t.Fatalf("Location = %q, want /login", loc)
	}
	set := rec.Result().Cookies()
	var locale *http.Cookie
	for _, c := range set {
		if c.Name == page.LocaleCookie {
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
	if locale.MaxAge != page.LocaleCookieMaxAge {
		t.Fatalf("cookie MaxAge = %d, want %d", locale.MaxAge, page.LocaleCookieMaxAge)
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

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if loc := rec.Header().Get("Location"); loc != "/login" {
		t.Fatalf("Location = %q, want /login", loc)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == page.LocaleCookie {
			t.Fatalf("unexpected locale cookie for bad lang: %+v", c)
		}
	}
}

func TestHandleLocaleSanitizesNext(t *testing.T) {
	server := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/locale?lang=it&next=https://evil.example/phish", nil)
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if loc := rec.Header().Get("Location"); loc != "/" {
		t.Fatalf("Location = %q, want /", loc)
	}
}

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func TestRequestURLsAndCookieHelpers(t *testing.T) {
	t.Setenv("PUBLIC_BASE_URL", "")
	req := httptest.NewRequest(http.MethodGet, "http://attesta.local/", nil)
	if got := page.RequestOrigin(req); got != "http://attesta.local" {
		t.Fatalf("requestBaseURL = %q", got)
	}
	if got := pagetest.SiteOf("").InviteURL(req); got != "http://attesta.local/invite/accept" {
		t.Fatalf("inviteRedirectURL = %q", got)
	}

	t.Setenv("PUBLIC_BASE_URL", "https://app.example")
	if got := pagetest.SiteOf("").InviteURL(req); got != "https://app.example/invite/accept" {
		t.Fatalf("configured invite redirect = %q", got)
	}

	secureReq := httptest.NewRequest(http.MethodGet, "http://attesta.local/", nil)
	secureReq.Header.Set("X-Forwarded-Proto", "https")
	if got := page.RequestOrigin(secureReq); got != "https://attesta.local" {
		t.Fatalf("secure requestBaseURL = %q", got)
	}

	hostlessReq := httptest.NewRequest(http.MethodGet, "/", nil)
	hostlessReq.Host = ""
	if got := page.RequestOrigin(hostlessReq); got != "http://localhost:3000" {
		t.Fatalf("hostless requestBaseURL = %q", got)
	}
}

package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestRequestedRoleSlugs(t *testing.T) {
	form := url.Values{}
	form["roles"] = []string{" qa-reviewer ", "org-admin"}
	got := requestedRoleSlugs(form)
	if len(got) != 2 || got[0] != "qa-reviewer" || got[1] != "org-admin" {
		t.Fatalf("requestedRoleSlugs = %#v", got)
	}

	legacy := url.Values{}
	legacy.Set("role", " dep2 ")
	got = requestedRoleSlugs(legacy)
	if len(got) != 1 || got[0] != "dep2" {
		t.Fatalf("requestedRoleSlugs legacy role = %#v, want [dep2]", got)
	}
}

func TestRequestURLsAndCookieHelpers(t *testing.T) {
	t.Setenv("PUBLIC_BASE_URL", "")
	req := httptest.NewRequest(http.MethodGet, "http://attesta.local/", nil)
	if got := page.RequestOrigin(req); got != "http://attesta.local" {
		t.Fatalf("requestBaseURL = %q", got)
	}
	if got := (&Server{site: pagetest.SiteOf("")}).accountPages().resetRedirectURL(req); got != "http://attesta.local/reset/confirm" {
		t.Fatalf("resetRedirectURL = %q", got)
	}
	if got := (&Server{site: pagetest.SiteOf("")}).accountPages().verifyRedirectURL(req); got != "http://attesta.local/verify/confirm" {
		t.Fatalf("verifyRedirectURL = %q", got)
	}
	if got := pagetest.SiteOf("").InviteURL(req); got != "http://attesta.local/invite/accept" {
		t.Fatalf("inviteRedirectURL = %q", got)
	}

	t.Setenv("PUBLIC_BASE_URL", "https://app.example")
	if got := (&Server{site: pagetest.SiteOf("")}).accountPages().resetRedirectURL(req); got != "https://app.example/reset/confirm" {
		t.Fatalf("configured reset redirect = %q", got)
	}
	if got := (&Server{site: pagetest.SiteOf("")}).accountPages().verifyRedirectURL(req); got != "https://app.example/verify/confirm" {
		t.Fatalf("configured verify redirect = %q", got)
	}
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
	noticeReq := httptest.NewRequest(http.MethodGet, "http://attesta.local/my?notice=home_notice_email_verified", nil)
	if got := requestNotice(noticeReq); got != "home_notice_email_verified" {
		t.Fatalf("requestNotice = %q", got)
	}
	if got := requestNotice(nil); got != "" {
		t.Fatalf("nil request notice = %q", got)
	}
}

func TestStableOrgHelpers(t *testing.T) {
	orgID := stableOrgObjectID("Acme")
	if orgID == primitive.NilObjectID {
		t.Fatal("stable org object id should not be nil")
	}
}

func TestIsDuplicateSlugError(t *testing.T) {
	if isDuplicateSlugError(nil) {
		t.Fatal("nil error should not be duplicate slug")
	}
	if !isDuplicateSlugError(errors.New("slug already exists")) {
		t.Fatal("expected slug already exists to match")
	}
	if !isDuplicateSlugError(errors.New("duplicate key")) {
		t.Fatal("expected duplicate key to match")
	}
	if isDuplicateSlugError(errors.New("boom")) {
		t.Fatal("unexpected duplicate slug match")
	}
}
